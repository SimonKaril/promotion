package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	pUtils "git.168tzi.com/cash/promotion/utils"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	SignInPromotionDisbursementWorkflowTaskQueue = "sign-in-promotion-disbursement-workflow"
)

func SignInPromotionDisbursementWorkflow(ctx workflow.Context, reward *model.UserSignInReward) (string, error) {
	retryPolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        time.Minute * 10,
		MaximumAttempts:        10,
		NonRetryableErrorTypes: []string{},
	}

	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
	}

	ctx = workflow.WithActivityOptions(ctx, options)

	var prom *model.Promotion
	err := workflow.ExecuteActivity(ctx, GetPromotion, reward.PromotionID).Get(ctx, &prom)
	if err != nil {
		return "", err
	}

	var user *users.User
	err = workflow.ExecuteActivity(ctx, GetUserActivity, reward.UserID).Get(ctx, &user)
	if err != nil {
		return "", err
	}

	var userBankType []string
	err = workflow.ExecuteActivity(ctx, GetUserBankTypeActivity, reward.UserID, user.CompanyId).Get(ctx, &userBankType)
	if err != nil {
		return "", err
	}
	proms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice([]*model.Promotion{prom}))
	if len(proms) == 0 {
		return "no promotion fit user bank type, skipping...", nil
	}
	proms = validPromotionByUserMemberType(getUserMemberType(user), proms)
	if len(proms) == 0 {
		return "no promotion fit user member type, skipping...", nil
	}
	currencyCond := reward.Extra.Data().ConditionCurrency
	amountFlowMultiplier, err := decimal.NewFromString(currencyCond.Extra.Data().PromotionRequireAmountFlowMultiplier)
	if err != nil {
		return "", err
	}

	txn := &model.PromotionTransaction{
		TransactionId:       reward.TransactionID,
		PromotionId:         reward.PromotionID,
		ConditionId:         reward.ConditionID,
		ConditionCurrencyId: reward.ConditionCurrencyID,
		UserId:              reward.UserID,
		Amount:              currencyCond.PromotionStable,
		Currency:            currencyCond.Currency,
		Key:                 prom.Key,
		Source:              promEnum.PromotionAwardSourceSignIn,
		CompanyId:           reward.CompanyID,
	}

	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, reward.CompanyID).Get(ctx, &companyBasicInfo)
	if err != nil {
		return "", err
	}
	timezone := "UTC"
	orderPrefix := ""
	if companyBasicInfo != nil {
		timezone = companyBasicInfo.Timezone
		orderPrefix = companyBasicInfo.OrderPrefix
	}

	grantArgs := grantPromotionBonusArgs{
		PromTransaction:            txn,
		Currency:                   currencyCond.Currency,
		UserId:                     reward.UserID,
		CompanyId:                  reward.CompanyID,
		PromotionAmount:            currencyCond.PromotionStable,
		PromotionRequireAmountFlow: currencyCond.PromotionStable.Mul(amountFlowMultiplier),
		PromotionType:              prom.Key,
		Promotion:                  prom,
		Timezone:                   timezone,
		OrderPrefix:                orderPrefix,
	}

	var grantResp *cashFlow.GrantPromotionResponse
	err = workflow.ExecuteActivity(ctx, grantUserReward, txn, reward, grantArgs).Get(ctx, &grantResp)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sign in promotion disbursement for user(%d:%d) success", reward.UserID, reward.ID), nil
}

// grantUserReward 在单 activity 内串起完整的签到发放流程：
//   - 顶部加 Redis 锁 + 检查 sign_in_reward.AwardStatus；若已是 Collected 则进 catch_dup 同款查询：
//     找到 status=1 行 → 复用其 NewUniqueKey 合成 success 返回；找不到 → 真重复领取/状态不一致，回 error
//   - 主流程：tx1(insert promotion_transaction status=0 + save reward Collected) → gRPC →
//     tx2 把 status 翻 1 / tx3 软删 status=2 + revert reward 回 WaitCollect
//   - tx1 撞唯一键也走 tryReuseGrantedTxns；catch_dup 没命中 status=1 → 回 error 等对账
func grantUserReward(ctx context.Context, txn *model.PromotionTransaction, reward *model.UserSignInReward, grantArgs grantPromotionBonusArgs) (*cashFlow.GrantPromotionResponse, error) {
	var err error
	var lock *redis.RedisLock
	defer func() {
		pUtils.Unlock(ctx, lock)
	}()
	lock, err = CommonLock(ctx, getSignInDisbursementKey(reward.ID, reward.UserID))
	if err != nil {
		return nil, err
	}

	signInReward, err := svcCtx.Dao.SignInRewardDao().Get(ctx, reward.ID)
	if err != nil {
		return nil, err
	}

	if signInReward.AwardStatus == int8(promotion.SignInAwardStatus_SignInAwardStatusCollected) {
		// reward 已经被标记为 Collected：可能是上次 attempt 成功后响应丢失，retry 时进到这里
		// 走 catch_dup 同款逻辑：以 (transaction_id, promotion_id, condition_id) 查存量，
		// 命中 status=1 → 复用 NewUniqueKey 合成 success；找不到 → 真重复发，回 error 等人工
		if resp, ok := tryReuseGrantedTxns(ctx, []*model.PromotionTransaction{txn}, grantArgs.ToCashFlowGrantPromotionRequest()); ok {
			logx.WithContext(ctx).Infof("grantUserReward reuse granted txn for reward(%d:%d)", reward.UserID, reward.ID)
			return resp, nil
		}
		return nil, fmt.Errorf("reward has already disbursed: %+v", reward)
	}

	newUniqueKey := txn.GetNewUniqueKeyWithPrefix(grantArgs.OrderPrefix, grantArgs.Timezone)
	txn.NewUniqueKey = newUniqueKey
	txn.Status = pUtils.Int8Ptr(promEnum.PromotionTransactionStatusPending)
	grantArgs.PromTransaction = txn

	rewardOriginalStatus := reward.AwardStatus
	rewardOriginalCollectedTime := reward.CollectedTime

	// tx1
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			return svcCtx.Dao.PromotionTransactionDao().Create(ctx, txn)
		},
		func(ctx context.Context) error {
			reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusCollected)
			reward.CollectedTime = time.Now().UnixMilli()
			return svcCtx.Dao.SignInRewardDao().Save(ctx, reward)
		},
	})
	if err != nil {
		// tx1 失败时把内存里被翻过的 reward 状态再翻回去，避免被外层意外读到
		reward.AwardStatus = rewardOriginalStatus
		reward.CollectedTime = rewardOriginalCollectedTime
		if utils.IsDuplicateKeyError(err) {
			if resp, ok := tryReuseGrantedTxns(ctx, []*model.PromotionTransaction{txn}, grantArgs.ToCashFlowGrantPromotionRequest()); ok {
				logx.WithContext(ctx).Infof("grantUserReward reuse granted txn after dup-key for reward(%d:%d)", reward.UserID, reward.ID)
				return resp, nil
			}
			return nil, errors.Wrapf(err, "dup key but no granted match for reward(%d:%d)", reward.UserID, reward.ID)
		}
		return nil, err
	}
	resp, grpcErr := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, grantArgs.ToCashFlowGrantPromotionRequest())
	if grpcErr == nil && resp.BaseResp.Code != svcErr.Success {
		grpcErr = errors.Errorf("GrantPromotion err(%+v)", resp.BaseResp)
	}
	if grpcErr != nil {
		// tx3: 软删 promotion_transaction(status=2) + 把 reward 复位为 WaitCollect/CollectedTime=0
		// 即便 tx3 自己也失败，最坏结果是留下 status=0 的孤儿行 + reward.Collected，对账可识别
		if compErr := compensateFailedSignInGrant(ctx, txn.Id, reward); compErr != nil {
			logx.WithContext(ctx).Errorf("compensateFailedSignInGrant reward(%d:%d) err: %v", reward.UserID, reward.ID, compErr)
		}
		return nil, grpcErr
	}

	if err := svcCtx.Dao.PromotionTransactionDao().UpdateStatusByIds(ctx, []int64{txn.Id}, promEnum.PromotionTransactionStatusGranted); err != nil {
		return nil, errors.Wrapf(err, "UpdateStatusByIds(granted) failed for reward(%d:%d)", reward.UserID, reward.ID)
	}

	logic.PromotionTransactionSync(ctx, svcCtx, *txn, svcCtx.Kafka)

	return resp, nil
}

// compensateFailedSignInGrant 在 gRPC 失败后被调到：tx 内把 promotion_transaction 软删 + 标 status=2，
// 并把 user_sign_in_reward 从 Collected 复位回 WaitCollect / CollectedTime=0，让用户能再次发起领取
func compensateFailedSignInGrant(ctx context.Context, txnId int64, reward *model.UserSignInReward) error {
	if txnId == 0 && reward == nil {
		return nil
	}
	return svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			if txnId == 0 {
				return nil
			}
			return svcCtx.Dao.PromotionTransactionDao().SoftDeleteAndMarkFailed(ctx, []int64{txnId})
		},
		func(ctx context.Context) error {
			if reward == nil || reward.ID == 0 {
				return nil
			}
			reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect)
			reward.CollectedTime = 0
			return svcCtx.Dao.SignInRewardDao().Save(ctx, reward)
		},
	})
}

func getSignInDisbursementKey(rewardId, userId int64) string {
	return fmt.Sprintf("sign-in-disbursement-%d-%d", userId, rewardId)
}

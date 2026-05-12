package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	pUtils "git.168tzi.com/cash/promotion/utils"
	"github.com/shopspring/decimal"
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

func grantUserReward(ctx context.Context, txn *model.PromotionTransaction, reward *model.UserSignInReward, grantArgs grantPromotionBonusArgs) (*cashFlow.GrantPromotionResponse, error) {
	var err error
	// 加锁防止重复发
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
		return nil, fmt.Errorf("reward has already disbursed: %+v", reward)
	}
	var resp *cashFlow.GrantPromotionResponse

	newUniqueKey := txn.GetNewUniqueKeyWithPrefix(grantArgs.OrderPrefix, grantArgs.Timezone)
	txn.NewUniqueKey = newUniqueKey
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			err = svcCtx.Dao.PromotionTransactionDao().Create(ctx, txn)
			return err
		},
		func(ctx context.Context) error {
			reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusCollected)
			reward.CollectedTime = time.Now().UnixMilli()
			err = svcCtx.Dao.SignInRewardDao().Save(ctx, reward)
			return err
		},
		func(ctx context.Context) error {
			resp, err = GrantPromotionBonusActivity(ctx, grantArgs.ToCashFlowGrantPromotionRequest())
			return err
		},
	})
	if err == nil {
		logic.PromotionTransactionSync(ctx, svcCtx, *txn, svcCtx.Kafka)
	}
	return resp, err
}

func getSignInDisbursementKey(rewardId, userId int64) string {
	return fmt.Sprintf("sign-in-disbursement-%d-%d", userId, rewardId)
}

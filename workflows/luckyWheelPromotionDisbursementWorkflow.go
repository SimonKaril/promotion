package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	LuckyWheelPromotionDisbursementWorkflowTaskQueue = "lucky-wheel-promotion-disbursement-workflow"
)

// LuckyWheelPromotionDisbursementWorkflow 转盘奖励发放：
//  1. promotion_transaction 在上游 DrawLuckyWheel/AutoLottery 里就已经 commit（status=0 pending）
//  2. 这里调 GrantLuckyWheelPromotionActivity → 内部带幂等 + 翻 status=1
//  3. 失败兜底：activity 自身的 RetryPolicy 跑完 10 次仍失败 → 工作流层调 CompensateFailedLuckyWheelGrantActivity
//     soft-delete + status=2，把"号称已发放但实际未到账"的孤儿行清理掉，留审计 + 阻止后续重发
func LuckyWheelPromotionDisbursementWorkflow(ctx workflow.Context, input PromotionDisbursement) (string, error) {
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

	var txn *model.PromotionTransaction
	err := workflow.ExecuteActivity(ctx, GetPromotionTransactionActivity, input.TransactionId).Get(ctx, &txn)
	if err != nil {
		return "", err
	}
	if txn == nil {
		// 上游 row 不存在或已被 compensate 软删；不能盲目重发奖
		return "", errors.Errorf("lucky wheel transaction %s not found", input.TransactionId)
	}

	var prom *model.LuckyWheelPromotion
	err = workflow.ExecuteActivity(ctx, GetLuckyWheelPromotion, txn.PromotionId).Get(ctx, &prom)
	if err != nil {
		return "", err
	}

	var reward *model.LuckyWheelPrize
	err = workflow.ExecuteActivity(ctx, GetLuckyWheelPromotionAwardPrize, txn, prom).Get(ctx, &reward)
	if err != nil {
		return "", err
	}

	grantArgs := grantPromotionBonusArgs{
		PromTransaction:            txn,
		Currency:                   reward.Currency,
		UserId:                     txn.UserId,
		CompanyId:                  txn.CompanyId,
		PromotionAmount:            txn.Amount,
		PromotionRequireAmountFlow: txn.Amount.Mul(reward.PromotionRequireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeLuckyWheel),
		Promotion:                  &prom.Promotion,
	}
	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, txn.CompanyId).Get(ctx, &companyBasicInfo)
	if err != nil {
		return "", err
	}

	if companyBasicInfo != nil {
		grantArgs.Timezone = companyBasicInfo.Timezone
		grantArgs.OrderPrefix = companyBasicInfo.OrderPrefix
	}

	var grantResp *cashFlow.GrantPromotionResponse
	grantErr := workflow.ExecuteActivity(ctx, GrantLuckyWheelPromotionActivity, txn.Id, grantArgs).Get(ctx, &grantResp)
	if grantErr != nil {
		// 走到这里说明 activity 的 10 次重试都失败，这一笔 disbursement 没救了。
		// 即便 compensate 也失败也只是 status 留在 0 的孤儿行，对账可识别，不让 compensate 失败遮蔽真正的 grantErr
		compErr := workflow.ExecuteActivity(ctx, CompensateFailedLuckyWheelGrantActivity, txn.Id).Get(ctx, nil)
		if compErr != nil {
			logx.Errorf("CompensateFailedLuckyWheelGrantActivity txn(%d) err: %v", txn.Id, compErr)
		}
		return "", grantErr
	}

	return fmt.Sprintf("lucky wheel promotion disbursement for user(%d) success", input.UserId), nil
}

// GrantLuckyWheelPromotionActivity 包了一层幂等 + 翻态：
//   - 进来先 UnScoped 读 txn：status=1 直接返回成功（response 丢失场景的 retry 安全）；
//     status=2 + 软删 直接返回错误（上一次 attempt 已经 compensate，不能再发）；
//     status=0 才走真正 grant 流程
//   - 调 cashflow.GrantPromotion；成功后 UpdateStatusByIds → 1 并把 transaction sync 到 Kafka
//   - 任何阶段失败直接返回 error，让 Temporal 按 RetryPolicy 重试这个 activity 本身
//
// 注意：失败时不在这里 soft-delete，soft-delete 由工作流外层 CompensateFailedLuckyWheelGrantActivity 处理，
// 否则 retry 会立刻读到"已软删"自己拒绝，活动连一次重试都做不到
func GrantLuckyWheelPromotionActivity(ctx context.Context, txnId int64, grantArgs grantPromotionBonusArgs) (*cashFlow.GrantPromotionResponse, error) {
	current, err := svcCtx.Dao.PromotionTransactionDao().GetByIdUnscoped(ctx, txnId)
	if err != nil {
		return nil, errors.Wrapf(err, "GrantLuckyWheelPromotionActivity GetByIdUnscoped txn(%d)", txnId)
	}
	if current.DeleteTime > 0 {
		// 已被 compensate 软删，禁止重发
		return nil, errors.Errorf("lucky wheel txn(%d) already compensated (deleted)", txnId)
	}
	if current.Status != nil && *current.Status == promEnum.PromotionTransactionStatusGranted {
		// 上次 attempt 已经 grant 成功但响应没回到 Temporal，retry 进来直接合成 success
		logx.WithContext(ctx).Infof("GrantLuckyWheelPromotionActivity txn(%d) already granted, idempotent skip", txnId)
		return &cashFlow.GrantPromotionResponse{BaseResp: &cashFlow.BaseResponse{Code: svcErr.Success}}, nil
	}

	resp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, grantArgs.ToCashFlowGrantPromotionRequest())
	if err != nil {
		return nil, errors.Wrapf(err, "GrantLuckyWheelPromotionActivity GrantPromotion txn(%d)", txnId)
	}
	if resp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GrantLuckyWheelPromotionActivity GrantPromotion txn(%d) err(%+v)", txnId, resp.BaseResp)
	}

	if err := svcCtx.Dao.PromotionTransactionDao().UpdateStatusByIds(ctx, []int64{txnId}, promEnum.PromotionTransactionStatusGranted); err != nil {
		// status update 失败但 RPC 成功了：返回 error 让 Temporal 重试，下一次 attempt 会走幂等分支返回 success
		return nil, errors.Wrapf(err, "UpdateStatusByIds(granted) failed for lucky wheel txn(%d)", txnId)
	}

	logic.PromotionTransactionSync(ctx, svcCtx, *current, svcCtx.Kafka)
	return resp, nil
}

// CompensateFailedLuckyWheelGrantActivity 失败收尾：
// soft-delete + status=2，把这一笔"号称已抽中但实际没到账"的 promotion_transaction 留作审计但屏蔽常规查询。
// 注意：不会回滚奖品库存/用户抽奖次数 —— 这两者由 DrawLuckyWheel 内的 SQL 事务整体提交，业务上无法干净回滚（用户已经看到中奖结果）。
// 这一步的目的只是阻止下游 占成 / 报表把"未发放成功的奖"当成已发放
func CompensateFailedLuckyWheelGrantActivity(ctx context.Context, txnId int64) error {
	if txnId == 0 {
		return nil
	}
	current, err := svcCtx.Dao.PromotionTransactionDao().GetByIdUnscoped(ctx, txnId)
	if err != nil {
		return errors.Wrapf(err, "CompensateFailedLuckyWheelGrantActivity GetByIdUnscoped txn(%d)", txnId)
	}
	if current.DeleteTime > 0 {
		// 已被 compensate 过，幂等返回
		return nil
	}
	if current.Status != nil && *current.Status == promEnum.PromotionTransactionStatusGranted {
		// 极小概率：grant 成功但 Temporal heartbeat 丢失导致工作流以为失败 → 不能 compensate
		logx.WithContext(ctx).Errorf("CompensateFailedLuckyWheelGrantActivity skip granted txn(%d)", txnId)
		return nil
	}
	return svcCtx.Dao.PromotionTransactionDao().SoftDeleteAndMarkFailed(ctx, []int64{txnId})
}

func GetLuckyWheelPromotion(ctx context.Context, promotionId int64) (*model.LuckyWheelPromotion, error) {
	luckyWheelPromotion, err := svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotionId, db.UnScoped())
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion err(%+v)", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

func GetLuckyWheelPromotionAwardPrize(ctx context.Context, tran *model.PromotionTransaction, prom *model.LuckyWheelPromotion) (*model.LuckyWheelPrize, error) {
	var reward *model.LuckyWheelPrize
	for _, prize := range prom.LuckyWheelPrizeList {
		if prize.Id == tran.ConditionCurrencyId {
			reward = &prize
			break
		}
	}
	if reward == nil {
		logx.WithContext(ctx).Errorf("lucky wheel prize not found (%+v)", tran)
		return nil, fmt.Errorf("lucky wheel prize not found (%+v)", tran)
	}

	return reward, nil
}

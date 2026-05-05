package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	LuckyWheelPromotionDisbursementWorkflowTaskQueue = "lucky-wheel-promotion-disbursement-workflow"
)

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
	err = workflow.ExecuteActivity(ctx, GrantPromotionBonusActivity, grantArgs.ToCashFlowGrantPromotionRequest()).Get(ctx, &grantResp)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("lucky wheel promotion disbursement for user(%d) success", input.UserId), nil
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

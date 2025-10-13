package workflows

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"time"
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

	grantArgs := grantPromotionBonusArgs{
		PromTransaction:            txn,
		Currency:                   currencyCond.Currency,
		UserId:                     reward.UserID,
		CompanyId:                  reward.CompanyID,
		PromotionAmount:            currencyCond.PromotionStable,
		PromotionRequireAmountFlow: currencyCond.PromotionStable.Mul(amountFlowMultiplier),
		PromotionType:              prom.Key,
		Promotion:                  prom,
	}

	var grantResp *cashFlow.GrantPromotionResponse
	err = workflow.ExecuteActivity(ctx, GrantPromotionBonusActivity, grantArgs.ToCashFlowGrantPromotionRequest()).Get(ctx, &grantResp)
	if err != nil {
		return "", err
	}
	var success bool
	err = workflow.ExecuteActivity(ctx, saveTxnAndUserReward, txn, reward).Get(ctx, &success)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sign in promotion disbursement for user(%d:%d) success", reward.UserID, reward.ID), nil
}

func saveTxnAndUserReward(ctx context.Context, txn *model.PromotionTransaction, reward *model.UserSignInReward) (bool, error) {
	return true, svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err := svcCtx.Dao.PromotionTransactionDao().Create(ctx, txn)
			return err
		},
		func() error {
			reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusCollected)
			reward.CollectedTime = time.Now().UnixMilli()
			err := svcCtx.Dao.SignInRewardDao().Save(ctx, reward)
			return err
		},
	})
}

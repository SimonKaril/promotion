package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"gorm.io/gorm"
)

const (
	InvitePromotionDisbursementWorkflowTaskQueue = "invite-promotion-disbursement-workflow"
)

type PromotionDisbursement struct {
	TransactionId string
	UserId        int64
}

func InvitePromotionDisbursementWorkflow(ctx workflow.Context, input PromotionDisbursement) (string, error) {
	retryPolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        600 * time.Second,
		MaximumAttempts:        10,
		NonRetryableErrorTypes: []string{},
	}

	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
	}
	ctx = workflow.WithActivityOptions(ctx, options)

	var tran *model.PromotionTransaction
	err := workflow.ExecuteActivity(ctx, GetPromotionTransactionActivity, input.TransactionId).Get(ctx, &tran)
	if err != nil {
		return "", err
	}

	if tran == nil {
		return "", errors.New(fmt.Sprintf("transaction %s not found", input.TransactionId))
	}

	invitePromotion := tran.Extra.Data().InvitePromotionSnapshot
	if invitePromotion == nil {
		return "", errors.Errorf("invite promotion of promotion transaction: %d is nil", tran.Id)
	}

	var (
		userId                      int64
		currency                    string
		amount                      decimal.Decimal
		requireAmountFlowMultiplier *decimal.Decimal
	)

	userId = tran.UserId
	amount = tran.Amount

	// receivedData中的userId为邀请人id
	// 如果promotion transaction的userId是邀请人id，则是邀请人奖励, 否则是被邀请人奖励\
	// 邀请人奖励流水倍数在InvitationPromotionCondition， 被邀请人奖励流水倍数在InviteePromotionCondition
	if userId == input.UserId {
		requireAmountFlowMultiplier, currency = findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion, tran.ConditionId, tran.ConditionCurrencyId)
	} else {
		promCustom := invitePromotion.InvitePromotionCustom
		requireAmountFlowMultiplier = &promCustom.PromotionRequireAmountFlowMultiplier
		for _, currencyInfo := range promCustom.CurrencyAmountInfoList {
			if currencyInfo.Id == tran.ConditionCurrencyId {
				currency = currencyInfo.Currency
				break
			}
		}
	}

	if requireAmountFlowMultiplier == nil || currency == "" {
		return "", errors.Errorf("requireAmountFlowMultiplier currency is undefined promotion(%+v) transaction (%+v)", invitePromotion, tran)
	}

	grantArgs := grantPromotionBonusArgs{
		PromTransaction:            tran,
		CompanyId:                  tran.CompanyId,
		Currency:                   currency,
		UserId:                     userId,
		PromotionAmount:            amount,
		PromotionRequireAmountFlow: amount.Mul(*requireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeInvite),
		Promotion:                  &invitePromotion.Promotion,
	}
	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, tran.CompanyId).Get(ctx, &companyBasicInfo)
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

	return fmt.Sprintf("invite promotion disbursement for user(%d) success", input.UserId), nil
}

func findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion *model.InvitePromotion, conditionId, conditionCurrencyId int64) (*decimal.Decimal, string) {
	var cond *model.InvitePromotionCondition
	var currency string
	for _, condition := range invitePromotion.InvitationPromotionConditionList {
		if condition.Id == conditionId {
			cond = &condition
			break
		}
	}
	if cond == nil {
		return nil, currency
	}
	for _, currencyInfo := range cond.CurrencyAmountInfoList {
		if currencyInfo.Id == conditionCurrencyId {
			currency = currencyInfo.Currency
			break
		}
	}

	return &cond.PromotionRequireAmountFlowMultiplier, currency
}

func GetPromotionTransactionActivity(ctx context.Context, transactionId string) (*model.PromotionTransaction, error) {
	tran, err := svcCtx.Dao.PromotionTransactionDao().Get(ctx, transactionId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return tran, nil
}

func GetCompanyBasicInfoActivity(ctx context.Context, companyId int64) (*system.CompanyBasicInfo, error) {
	companyBasicInfo, err := system.NewSystemClient(svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(ctx, &system.GetCompanyBasicInfoRequest{CompanyId: companyId})
	if err != nil {
		return nil, err
	}
	if companyBasicInfo.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetCompanyBasicInfo err(%+v)", companyBasicInfo.BaseResp)
	}
	return companyBasicInfo.CompanyBasicInfo, nil
}

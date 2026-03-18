package workflows

import (
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func LuckyWheelPromotionWorkflow(ctx workflow.Context, currency string, userId, createTime int64) (string, error) {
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

	traceId := GetLuckyWheelPromotionTraceId(userId, createTime, currency)
	traceCtx := GetTraceCtxFromTraceId(traceId)
	logx.WithContext(traceCtx).Infof("LuckyWheelPromotionWorkflow start")

	var user *users.User
	err := workflow.ExecuteActivity(ctx, GetUserActivity, userId).Get(ctx, &user)
	if err != nil {
		return "", err
	}
	var prom *model.LuckyWheelPromotion
	err = workflow.ExecuteActivity(ctx, GetAvailableLuckyWheelPromotionActivity, traceId, user.CompanyId, createTime).Get(ctx, &prom)
	if err != nil {
		return "", err
	}
	if prom == nil {
		return "", nil
	}

	//var userBankType []string
	//err = workflow.ExecuteActivity(ctx, GetUserBankTypeActivity, userId, user.CompanyId).Get(ctx, &userBankType)
	//if err != nil {
	//	return "", err
	//}
	//proms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice([]*model.LuckyWheelPromotion{prom}))
	//if len(proms) == 0 {
	//	return "no promotion fit user bank type, skipping...", nil
	//}
	//proms = validPromotionByUserMemberType(getUserMemberType(user), proms)
	//if len(proms) == 0 {
	//	return "no promotion fit user member type, skipping...", nil
	//}
	if user.CreateTime > prom.Promotion.MemberCreateEnd || user.CreateTime < prom.Promotion.MemberCreateStart {
		return fmt.Sprintf("user: %d is not suitable for prom: %d", user.Id, prom.Id), nil
	}

	naturalPeriod, err := getNaturalPeriod(prom, currency)
	if err != nil {
		return "", err
	}

	var company *users.Company
	err = workflow.ExecuteActivity(ctx, GetCompanyActivity, user.CompanyId).Get(ctx, &company)
	if err != nil {
		return "", err
	}

	timezone := "UTC"
	if company != nil && company.CompanyExtra != nil && company.CompanyExtra.Timezone != "" {
		timezone = company.CompanyExtra.Timezone
	}

	determinedStartTime, err := determineStartTimeOfLifeCycle(createTime, naturalPeriod, timezone)
	if err != nil {
		return "", err
	}

	var startTime int64
	var record *model.UserJoinRecord
	if prom.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		err = workflow.ExecuteActivity(ctx, GetUserJoinedRecord, user.Id, prom.Promotion).Get(ctx, &record)
		if err != nil {
			return "", err
		}

		if record.QuitTime != 0 || record.CompleteTime != 0 {
			return fmt.Sprintf("user:%d is not joined this promotion, quit:%d, complete:%d", user.Id, record.QuitTime, record.CompleteTime), nil
		}

		startTime = record.JoinTime
	} else {
		if user.CreateTime > prom.Promotion.EventStart {
			startTime = user.CreateTime
		} else {
			startTime = prom.Promotion.EventStart
		}
	}

	if startTime > determinedStartTime {
		determinedStartTime = startTime
	}

	userWalletFuture := workflow.ExecuteActivity(ctx, ListUserWalletActivity, &finance.ListUserWalletRequest{
		UserId:   userId,
		Currency: currency,
		Type:     finance.WalletType_Cash,
		ForceDB:  true,
	})
	userDepositFuture := workflow.ExecuteActivity(ctx, SumAmountForUserDepositActivity, &cashFlow.SumAmountForUserDepositRequest{
		UserId:          userId,
		Currency:        currency,
		CreateTimeStart: determinedStartTime,
		CreateTimeEnd:   time.Now().UnixMilli(),
	})
	userAmountFuture := workflow.ExecuteActivity(ctx, SumUserAmountFlowActivity, &finance.SumUserAmountFlowRequest{
		UserId:    userId,
		Currency:  currency,
		StartTime: determinedStartTime,
		EndTime:   time.Now().UnixMilli(),
	})
	var (
		wallets       []*finance.Wallet
		depositAmount decimal.Decimal
		amountFlow    decimal.Decimal
	)
	err = userWalletFuture.Get(ctx, &wallets)
	if err != nil {
		return "", err
	}
	err = userDepositFuture.Get(ctx, &depositAmount)
	if err != nil {
		return "", err
	}
	err = userAmountFuture.Get(ctx, &amountFlow)
	if err != nil {
		return "", err
	}

	var userAmountFlow *model.UserAmountFlow
	err = workflow.ExecuteActivity(ctx, GetUserWithdrawFlowActivity, UserAmountFlowContext{
		UserId:                       userId,
		PromotionId:                  prom.PromotionId,
		Currency:                     currency,
		WalletTotalRequireAmountFlow: wallets[0].TotalRequireAmountFlow,
		WalletTotalAmountFlow:        wallets[0].TotalAmountFlow,
	}).Get(ctx, &userAmountFlow)
	if err != nil {
		return "", err
	}
	walletTotalRequireAmountFlow, _ := decimal.NewFromString(wallets[0].TotalRequireAmountFlow)
	walletTotalAmountFlow, _ := decimal.NewFromString(wallets[0].TotalAmountFlow)
	currentWalletRequireAmountFlow := walletTotalRequireAmountFlow.Sub(walletTotalAmountFlow)
	if currentWalletRequireAmountFlow.GreaterThan(decimal.Zero) {
		return fmt.Sprintf("user:%d withdraw require amount flow is not reached: %d", userId, currentWalletRequireAmountFlow.IntPart()), nil
	}

	var message string
	err = workflow.ExecuteActivity(ctx, ProcessLuckyWheelPromotionActivity, ProcessLuckyWheelActivityContext{
		UserId:          userId,
		DepositAmount:   depositAmount,
		TotalAmountFlow: amountFlow,
		UserAmountFlow:  userAmountFlow,
		Prom:            prom,
		Timezone:        timezone,
		TraceId:         traceId,
		NaturalPeriod:   naturalPeriod,
		KeyTime:         determinedStartTime,
	}).Get(ctx, &message)
	if err != nil {
		return "", err
	}

	return message, nil
}

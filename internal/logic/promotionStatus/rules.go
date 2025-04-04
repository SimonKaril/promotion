package promotionStatus

import (
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"time"
)

type Rule func(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error)

func evaluateStatusWithRules(ctx *Context, rules []Rule) (promotion.PromotionStatus, bool) {
	for _, rule := range rules {
		status, canQuit, err := rule(ctx)
		if err != nil {
			ctx.Logic.Errorf("evaluateStatusWithRules failed: %+v", err)
			return ctx.DefaultStatus, false
		}
		if status != promotion.PromotionStatus_PromotionStatusUnknown {
			return status, canQuit
		}
	}
	return ctx.DefaultStatus, false
}

func unJoinedPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	status = promotion.PromotionStatus_PromotionStatusCanJoin
	// Check first deposit status only for FirstDeposit promotions
	if ctx.PromotionType == promotion.PromotionType_PromotionTypeFirstDeposit {
		status, err = validateFirstDepositStatus(ctx)
		return
	}

	// Original game promotion check
	if ctx.Mode == promotion.PromotionMode_PromotionModeGame {
		if ctx.GameWalletExist {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
		if ctx.HasProcessingGamePromotion {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
	}

	return
}

func manualJoinPromotionStatusRule(statusCtx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	canQuit = false
	if statusCtx.JoinRecord.Promotion.Key == int32(promotion.PromotionType_PromotionTypeRegister) {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if statusCtx.JoinRecord.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if statusCtx.JoinRecord.QuitTime > 0 {
		if statusCtx.TransactionCount > 0 && statusCtx.PromotionType != promotion.PromotionType_PromotionTypeLuckyWheel {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}

		switch statusCtx.JoinRecord.Promotion.Mode {
		case promotion.PromotionMode_PromotionModeGame:
			if statusCtx.GameWalletExist || statusCtx.HasProcessingGamePromotion {
				status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			} else {
				if statusCtx.PromotionType != promotion.PromotionType_PromotionTypeFirstDeposit {
					status = promotion.PromotionStatus_PromotionStatusCanJoin
					return
				}

				status, err = validateFirstDepositStatus(statusCtx)
			}
		case promotion.PromotionMode_PromotionModeCash:
			if statusCtx.PromotionType == promotion.PromotionType_PromotionTypeFirstDeposit {
				status, err = validateFirstDepositStatus(statusCtx)
				return
			} else if statusCtx.PromotionType == promotion.PromotionType_PromotionTypeLuckyWheel {
				//转盘活动在退出后的隔天才能加入，todo: 2025.04.14版本转盘活动不可主动参与，先留着备用
				day := utils.CalculateTimeDayDifference(statusCtx.JoinRecord.QuitTime, time.Now().UnixMilli(), "")
				if day == 0 {
					status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
					return
				}
			}

			status = promotion.PromotionStatus_PromotionStatusCanJoin
		}
		return
	}

	status = promotion.PromotionStatus_PromotionStatusProcessing
	if statusCtx.TransactionCount == 0 {
		canQuit = true
	}

	return
}

func defaultJoinPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	switch ctx.PromotionType {
	case promotion.PromotionType_PromotionTypeRegister:
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return

	case promotion.PromotionType_PromotionTypeFirstDeposit:
		firstDepositStatus, rpcErr := getFirstDepositPromotionStatus(ctx.Logic, ctx.JoinRecord.Promotion, ctx.UserId, ctx.TransactionCount)
		if rpcErr != nil {
			return 0, false, rpcErr
		}
		status = firstDepositStatus
		return

	case promotion.PromotionType_PromotionTypeInvite,
		promotion.PromotionType_PromotionTypeDeposit:
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		status = promotion.PromotionStatus_PromotionStatusProcessing
		return
	}

	return
}

func validateFirstDepositStatus(ctx *Context) (status promotion.PromotionStatus, err error) {
	status = promotion.PromotionStatus_PromotionStatusCanJoin
	firstDepositResp, rpcErr := cashFlow.NewCashFlowClient(ctx.Logic.GetSvcCtx().CashFlowCli.Conn()).GetFirstDepositOrder(
		ctx.Logic.GetCtx(),
		&cashFlow.GetFirstDepositOrderRequest{UserId: ctx.UserId},
	)
	if rpcErr != nil {
		ctx.Logic.Errorf("GetFirstDepositOrder failed: %+v, userId: %d", rpcErr, ctx.UserId)
		status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		err = rpcErr
		return
	}

	if firstDepositResp.BaseResp.Code == svcErr.SvcErrorNoRecord && firstDepositResp.DepositOrder == nil {
		return
	}

	if firstDepositResp.BaseResp.Code != svcErr.Success {
		status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		return
	}

	status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
	return
}

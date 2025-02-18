package promotionStatus

import (
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/types/promotion"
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

func unjoinedPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	status = promotion.PromotionStatus_PromotionStatusCanJoin
	// Check first deposit status only for FirstDeposit promotions
	if ctx.PromotionType == promotion.PromotionType_PromotionTypeFirstDeposit {
		firstDepositResp, rpcErr := cashFlow.NewCashFlowClient(ctx.Logic.GetSvcCtx().CashFlowCli.Conn()).GetFirstDepositOrder(
			ctx.Logic.GetCtx(),
			&cashFlow.GetFirstDepositOrderRequest{UserId: ctx.UserId},
		)
		if rpcErr != nil {
			ctx.Logic.Errorf("GetFirstDepositOrder failed: %+v, userId: %d", rpcErr, ctx.UserId)
			ctx.Message = DepositStatusVerificationFailed
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			err = rpcErr
			return
		}

		if firstDepositResp.BaseResp.Code == svcErr.SvcErrorNoRecord && firstDepositResp.DepositOrder == nil {
			return
		}

		if firstDepositResp.BaseResp.Code != svcErr.Success {
			ctx.Message = DepositStatusVerificationFailed
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
		ctx.Message = AlreadyDeposited
		status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		return
	}

	// Original game promotion check
	if ctx.Mode == promotion.PromotionMode_PromotionModeGame {
		if ctx.GameWalletExist {
			ctx.Message = ActiveGameWallet
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
		if ctx.HasProcessingGamePromotion {
			ctx.Message = OngoingGamePromotion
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
		statusCtx.Message = RegisterPromotionCompleted
		return
	}
	if statusCtx.JoinRecord.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		statusCtx.Message = PromotionCompleted
		return
	}

	if statusCtx.JoinRecord.QuitTime > 0 {
		if statusCtx.TransactionCount > 0 {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			statusCtx.Message = CannotQuitWithTransaction
			return
		}

		switch statusCtx.JoinRecord.Promotion.Mode {
		case promotion.PromotionMode_PromotionModeGame:
			if statusCtx.GameWalletExist || statusCtx.HasProcessingGamePromotion {
				status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
				statusCtx.Message = OngoingGamePromotion
			} else {
				status = promotion.PromotionStatus_PromotionStatusCanJoin
			}
		case promotion.PromotionMode_PromotionModeCash:
			status = promotion.PromotionStatus_PromotionStatusCanJoin
		}
		statusCtx.Message = PromotionQuitted
		return
	}

	status = promotion.PromotionStatus_PromotionStatusProcessing
	statusCtx.Message = PromotionProcessing
	if statusCtx.TransactionCount == 0 {
		canQuit = true
	}

	return
}

func defaultJoinPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	switch ctx.PromotionType {
	case promotion.PromotionType_PromotionTypeRegister:
		status = promotion.PromotionStatus_PromotionStatusCompleted
		ctx.Message = RegisterPromotionCompleted
		return

	case promotion.PromotionType_PromotionTypeFirstDeposit:
		firstDepositStatus, rpcErr := getFirstDepositPromotionStatus(ctx.Logic, ctx.JoinRecord.Promotion, ctx.UserId, ctx.TransactionCount)
		if rpcErr != nil {
			return 0, false, rpcErr
		}
		status = firstDepositStatus
		if status == promotion.PromotionStatus_PromotionStatusCompleted {
			ctx.Message = FirstDepositPromotionCompleted
		} else {
			ctx.Message = DepositPromotionProcessing
		}
		return

	case promotion.PromotionType_PromotionTypeInvite,
		promotion.PromotionType_PromotionTypeDeposit:
		status = promotion.PromotionStatus_PromotionStatusProcessing
		ctx.Message = PromotionProcessing
		return
	}

	return
}

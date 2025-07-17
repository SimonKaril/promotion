package promotionStatus

import (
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
	if ctx.UserCreateTime < ctx.Prom.MemberCreateStart || ctx.UserCreateTime > ctx.Prom.MemberCreateEnd {
		status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		return
	}

	if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
		//转盘活动在退出后的隔天才能加入，todo: 2025.04.14版本转盘活动不可主动参与，先留着备用
		day := utils.CalculateTimeDayDifference(ctx.JoinRecord.QuitTime, time.Now().UnixMilli(), "")
		if day == 0 {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
	}

	// Original game promotion check
	if ctx.Prom.Mode == promotion.PromotionMode_PromotionModeGame {
		if ctx.GameWalletExist {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
		if ctx.HasProcessingGamePromotion {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
	}

	// 首充送有点特殊
	if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeFirstDeposit) {
		status, err = validateFirstDepositStatus(ctx)
		return
	}

	return
}

func manualJoinPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	canQuit = false
	if ctx.JoinRecord.Promotion.Key == int32(promotion.PromotionType_PromotionTypeRegister) {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if ctx.JoinRecord.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if ctx.JoinRecord.QuitTime > 0 {
		if ctx.UserCreateTime < ctx.Prom.MemberCreateStart || ctx.UserCreateTime > ctx.Prom.MemberCreateEnd {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}

		// 去掉已派发活动金就不能再次参与或者退出活动的限制
		//if ctx.TransactionCount > 0 && ctx.Prom.Key != int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
		//	status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		//	return
		//}

		switch ctx.JoinRecord.Promotion.Mode {
		case promotion.PromotionMode_PromotionModeGame:
			// 去掉游戏钱包对活动参与的限制
			//if ctx.GameWalletExist || ctx.HasProcessingGamePromotion {
			if ctx.HasProcessingGamePromotion {
				status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			} else {
				if ctx.Prom.Key != int32(promotion.PromotionType_PromotionTypeFirstDeposit) {
					status = promotion.PromotionStatus_PromotionStatusCanJoin
					return
				}

				status, err = validateFirstDepositStatus(ctx)
			}
		case promotion.PromotionMode_PromotionModeCash:
			if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeFirstDeposit) {
				status, err = validateFirstDepositStatus(ctx)
				return
			} else if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
				//转盘活动在退出后的隔天才能加入，todo: 2025.04.14版本转盘活动不可主动参与，先留着备用
				day := utils.CalculateTimeDayDifference(ctx.JoinRecord.QuitTime, time.Now().UnixMilli(), "")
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
	// 去掉已派发活动金就不能再次参与或者退出活动的限制
	//if ctx.TransactionCount == 0 {
	//	canQuit = true
	//}
	canQuit = true

	return
}

func manualQuitPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	canQuit = false
	status = promotion.PromotionStatus_PromotionStatusProcessing
	if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeRegister) {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if ctx.JoinRecord.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if ctx.JoinRecord.QuitTime > 0 {
		// 去掉已派发活动金就不能再次参与或者退出活动的限制
		//if ctx.TransactionCount > 0 && ctx.Prom.Key != int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
		//	status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		//	return
		//}

		if ctx.Prom.Key == int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
			//转盘活动在退出后的隔天才能加入，todo: 2025.04.14版本转盘活动不可主动参与，先留着备用
			day := utils.CalculateTimeDayDifference(ctx.JoinRecord.QuitTime, time.Now().UnixMilli(), "")
			if day == 0 {
				return
			}
		}
	}

	// 去掉已派发活动金就不能再次参与或者退出活动的限制
	//if ctx.TransactionCount == 0 {
	//	canQuit = true
	//}
	canQuit = true

	return
}

func defaultJoinPromotionStatusRule(ctx *Context) (status promotion.PromotionStatus, canQuit bool, err error) {
	key := promotion.PromotionType(ctx.Prom.Key)
	switch key {
	case promotion.PromotionType_PromotionTypeRegister:
		status = promotion.PromotionStatus_PromotionStatusCompleted
	case promotion.PromotionType_PromotionTypeInvite:
		status = promotion.PromotionStatus_PromotionStatusProcessing
	case promotion.PromotionType_PromotionTypeDeposit, promotion.PromotionType_PromotionTypeLuckyWheel, promotion.PromotionType_PromotionTypeFirstDeposit:
		if ctx.UserCreateTime < ctx.Prom.MemberCreateStart || ctx.UserCreateTime > ctx.Prom.MemberCreateEnd {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}
		if key == promotion.PromotionType_PromotionTypeFirstDeposit {
			firstDepositStatus, rpcErr := getFirstDepositPromotionStatus(ctx.Logic, ctx.Prom.Id, ctx.UserId, ctx.TransactionCount)
			err = rpcErr
			if rpcErr != nil {
				return
			}
			status = firstDepositStatus
		} else {
			status = promotion.PromotionStatus_PromotionStatusProcessing
		}
	}

	return
}

func validateFirstDepositStatus(ctx *Context) (status promotion.PromotionStatus, err error) {
	status = promotion.PromotionStatus_PromotionStatusCanJoin
	if ctx.HasFirstDepositOrder {
		status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
		return
	}

	return
}

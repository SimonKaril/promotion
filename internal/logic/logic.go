package logic

import (
	"reflect"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
)

func convertConditionsToAbstract(conditions interface{}) []types.AbstractPromotionCondition {
	result := make([]types.AbstractPromotionCondition, 0)
	val := reflect.ValueOf(conditions)
	if val.Kind() != reflect.Slice {
		return result
	}
	for i := 0; i < val.Len(); i++ {
		item := val.Index(i).Interface()
		if cond, ok := item.(types.AbstractPromotionCondition); ok {
			result = append(result, cond)
		}
	}

	return result
}

func checkPromotionValid(conditions interface{}, prom types.AbstractPromotion, key promotion.PromotionType) *promotion.BaseResponse {

	switch key {
	case promotion.PromotionType_PromotionTypeRegister: // 注册活动必须是默认参与的活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault {
			return packageBaseResponse(svcErr.SvcErrorPromotionJoinTypeMustBeDefault, svcErr.ErrorPromotionJoinTypeMustBeDefault)
		}
	case promotion.PromotionType_PromotionTypeInvite: // 邀请送必须是默认参与的现金活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault {
			return packageBaseResponse(svcErr.SvcErrorPromotionJoinTypeMustBeDefault, svcErr.ErrorPromotionJoinTypeMustBeDefault)
		}
		if prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return packageBaseResponse(svcErr.SvcErrorPromotionMustBeCash, svcErr.ErrorPromotionMustBeCash)
		}
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		if prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return packageBaseResponse(svcErr.SvcErrorPromotionMustBeCash, svcErr.ErrorPromotionMustBeCash)
		}
	case promotion.PromotionType_PromotionTypeSignIn:
		if prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return packageBaseResponse(svcErr.SvcErrorPromotionMustBeCash, svcErr.ErrorPromotionMustBeCash)
		}
	}

	if prom.GetMode() == promotion.PromotionMode_PromotionModeCash {
		return nil
	}

	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与
	abstractConditions := convertConditionsToAbstract(conditions)
	for _, condition := range abstractConditions {
		if condition.GetPromotionRequireAmountFlowMultiplier() <= 0 {
			return packageBaseResponse(svcErr.SvcErrorGamePromotionRequireAmountFlowMultiplierMustGraterThanZero, svcErr.ErrorGamePromotionRequireAmountFlowMultiplierMustGraterThanZero)
		}
	}
	//注册送可以为默认的游戏活动并且不需要检查活动类型数组
	if key == promotion.PromotionType_PromotionTypeRegister {
		return nil
	}

	if prom.GetJoin() == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		return packageBaseResponse(svcErr.SvcErrorPromotionJoinTypeMustBeManual, svcErr.ErrorPromotionJoinTypeMustBeManual)
	}

	//检查活动类型是否为空
	switch prom := prom.(type) {
	case types.AbstractPromotionCreate:
		if len(prom.GetGameTypes()) == 0 {
			return packageBaseResponse(svcErr.SvcErrorGameTypeIsNone, svcErr.ErrorGameTypeIsNone)
		}
	case types.AbstractPromotionUpdate:
		if len(prom.GetGameTypes()) == 0 {
			return packageBaseResponse(svcErr.SvcErrorGameTypeIsNone, svcErr.ErrorGameTypeIsNone)
		}
	}

	return nil
}

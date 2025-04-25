package logic

import (
	"fmt"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
	"reflect"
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

func checkPromotionValid(conditions interface{}, prom types.AbstractPromotion, key promotion.PromotionType) error {

	switch key {
	case promotion.PromotionType_PromotionTypeRegister: // 注册活动必须是默认参与的活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault {
			return fmt.Errorf("register promotion must be default join. prom: %v", prom)
		}
	case promotion.PromotionType_PromotionTypeInvite: // 邀请送必须是默认参与的现金活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault || prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return fmt.Errorf("invite promotion must be default join and cash mode. prom: %v", prom)
		}
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		if prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return fmt.Errorf("lucky wheel promotion must be cash mode. prom: %v", prom)
		}
	}

	if prom.GetMode() == promotion.PromotionMode_PromotionModeCash {
		return nil
	}

	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与
	abstractConditions := convertConditionsToAbstract(conditions)
	for _, condition := range abstractConditions {
		if condition.GetPromotionRequireAmountFlowMultiplier() <= 0 {
			return fmt.Errorf("promotion's condition requireAmountFlowMultiplier must be greater than 0. prom: %v, conditions:%v", prom, condition)
		}
	}
	//注册送可以为默认的游戏活动并且不需要检查活动类型数组
	if key == promotion.PromotionType_PromotionTypeRegister {
		return nil
	}

	if prom.GetJoin() == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		return fmt.Errorf("game promotion must be manual join. prom: %v", prom)
	}

	//检查活动类型是否为空
	switch prom.(type) {
	case types.AbstractPromotionCreate:
		promCreate := prom.(types.AbstractPromotionCreate)
		if len(promCreate.GetGameTypes()) == 0 {
			return fmt.Errorf("promotion's gameTypes mustn not be null. prom: %v", prom)
		}
	case types.AbstractPromotionUpdate:
		promUpdate := prom.(types.AbstractPromotionUpdate)
		if len(promUpdate.GetGameTypes()) == 0 {
			return fmt.Errorf("promotion's gameTypes mustn not be null. prom: %v", prom)
		}
	}

	return nil
}

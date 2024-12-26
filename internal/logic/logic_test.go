package logic

import (
	"fmt"
	"git.168tzi.com/cash/promotion/types/promotion"
	"testing"
)

func TestLogic_SliceToInterface(t *testing.T) {
	conditions := make([]*promotion.DepositPromotionConditionCreate, 0, 2)
	conditions = append(conditions, &promotion.DepositPromotionConditionCreate{PromotionRequireAmountFlowMultiplier: 13})
	conditions = append(conditions, &promotion.DepositPromotionConditionCreate{PromotionRequireAmountFlowMultiplier: 15})

	result := convertConditionsToAbstract(conditions)
	fmt.Printf("result %+v\n", result)
}

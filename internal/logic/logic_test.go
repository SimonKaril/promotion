package logic

import (
	"fmt"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/jinzhu/copier"
	"gorm.io/datatypes"
	"testing"
)

func TestLogic_SliceToInterface(t *testing.T) {
	conditions := make([]*promotion.DepositPromotionConditionCreate, 0, 2)
	conditions = append(conditions, &promotion.DepositPromotionConditionCreate{PromotionRequireAmountFlowMultiplier: 13})
	conditions = append(conditions, &promotion.DepositPromotionConditionCreate{PromotionRequireAmountFlowMultiplier: 15})

	result := convertConditionsToAbstract(conditions)
	fmt.Printf("result %+v\n", result)
}

func TestCopier(t *testing.T) {
	reward := &model.UserSignInReward{Extra: datatypes.NewJSONType(model.UserSignInRewardExtra{
		ConditionCurrency: model.SignInConditionCurrency{
			Id: 100,
			Extra: datatypes.NewJSONType(model.SignInConditionCurrencyExtra{
				PromotionRequireAmountFlowMultiplier: "10",
			})},
		TotalAmountRequireDateRangeLimit: 10,
	})}
	var origin model.UserSignInReward
	err := copier.Copy(&origin, reward)
	if err != nil {
		t.Error(err)
	}
	t.Logf("origin: %+v\n", origin)
	t.Logf("reward: %+v\n", reward)
}

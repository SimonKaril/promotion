package workflows

import (
	"fmt"
	"git.168tzi.com/cash/promotion/dao/model"
	"reflect"
	"testing"
)

func TestCommonFunc(t *testing.T) {
	userBankType := []string{"A"}
	registerProms := []model.RegisterPromotion{
		{
			Id: 1,
			Promotion: model.Promotion{
				Id:           11,
				BankTypeList: []string{"A"},
			},
		},
	}
	tRegisterProms := getPromotionByUserBankType(userBankType, ToParentPromotionSlice(registerProms))
	registerProms = ToConcreteSlice[model.RegisterPromotion](tRegisterProms)
	fmt.Printf("rPromos: %v, type: %s\n", registerProms, reflect.TypeOf(tRegisterProms[0]))

	proms := []model.Promotion{
		{
			Id:           11,
			BankTypeList: []string{"A"},
		},
	}
	tProms := getPromotionByUserBankType(userBankType, ToParentPromotionSlice(proms))
	proms = ToConcreteSlice[model.Promotion](tProms)
	fmt.Printf("promos: %v, type: %s", proms, reflect.TypeOf(tProms[0]))
}

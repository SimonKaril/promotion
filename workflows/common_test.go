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
				BankTypeList: []string{},
			},
		},
	}
	tRegisterProms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice(registerProms))
	if len(tRegisterProms) == 0 {
		t.Fatalf("当注册送银行类型为空时获取不到promotion")
	}

	registerProms[0].Promotion.BankTypeList = []string{"A"}
	tRegisterProms = validPromotionByUserBankType(userBankType, ToParentPromotionSlice(registerProms))
	if len(tRegisterProms) == 0 {
		t.Fatalf("当注册送银行类型相同时时获取不到promotion")
	}
	registerProms = ToConcreteSlice[model.RegisterPromotion](tRegisterProms)
	fmt.Printf("嵌套活动通过测试: %d--%d\n", registerProms[0].Id, registerProms[0].Promotion.Id)

	registerProms[0].Promotion.BankTypeList = []string{"B"}
	tRegisterProms = validPromotionByUserBankType(userBankType, ToParentPromotionSlice(registerProms))
	if len(tRegisterProms) > 0 {
		t.Fatalf("当注册送银行类型不同时获取到promotion了")
	}

	proms := []model.Promotion{
		{
			Id:           11,
			BankTypeList: []string{},
		},
	}
	tProms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice(proms))
	if len(tProms) == 0 {
		t.Fatalf("当活动银行类型为空时获取不到promotion")
	}

	proms[0].BankTypeList = []string{"A"}
	tProms = validPromotionByUserBankType(userBankType, ToParentPromotionSlice(proms))
	if len(tProms) == 0 {
		t.Fatalf("当活动银行类型相同时获取不到promotion")
	}
	proms = ToConcreteSlice[model.Promotion](tProms)
	fmt.Printf("单个活动通过测试: %d\n", proms[0].Id)

	proms[0].BankTypeList = []string{"B"}
	tProms = validPromotionByUserBankType(userBankType, ToParentPromotionSlice(proms))
	if len(tProms) > 0 {
		t.Fatalf("当活动银行类型不同时获取到了promotion")
	}
}

func TestCommonFunc2(t *testing.T) {
	rf := reflect.ValueOf(nil)
	if rf.Type().Kind() != reflect.Ptr {
		t.Fatalf("valuePtr parameter is not a pointer")
	}
}

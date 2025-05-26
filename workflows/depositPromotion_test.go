package workflows

import (
	"context"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"testing"
)

func TestLookupFirstDepositPromotionCondition(t *testing.T) {
	order := &mqMsg.DepositOrder{
		Id:                    5533142,
		CompanyId:             10002,
		UserId:                13991,
		CreatorId:             13991,
		Currency:              "USDT",
		DepositConfigId:       213,
		PayModeId:             104,
		MerchantId:            57,
		PayTypeId:             "vnd",
		Amount:                decimal.NewFromFloat(38.14925),
		Fee:                   decimal.Zero,
		RealFee:               decimal.NewFromFloat(3.814925),
		MerchantUniqueOrderId: "010009OIYPWW2ZGRCF7IHWVYCB7JLYNYIQ",
		ThirdPartyStatus:      1,
		ProcessStatus:         4,
		TransactionStatus:     0,
		RequireAmountFlow:     decimal.NewFromFloat(34.334325),
		DepositType:           0,
		DepositSubType:        0,
		AdminId:               0,
		DepositStatus:         1,
		CreateTime:            1748059985498,
		UpdateTime:            1748060043578,
		DeleteTime:            0,
		DepositConfig: mqMsg.DepositConfig{
			Id:         213,
			UserId:     10002,
			Currency:   "VND",
			CreateTime: 1733378921971,
			UpdateTime: 1747279118118,
			DeleteTime: 0,
		},
		PayCurrency: "VND",
		PayAmount:   decimal.NewFromFloat(1000000),
	}

	prom := &model.FirstDepositPromotion{
		Id:                  1,
		PromotionId:         1,
		DepositConfigIdList: []int64{213},
		CreatorId:           1,
		UpdaterId:           1,
		Extra:               datatypes.JSONType[model.FirstDepositPromotionExtra]{},
		AutoTimeStamp:       model.AutoTimeStamp{},
		Promotion:           model.Promotion{},
		FirstDepositPromotionConditionList: []model.FirstDepositPromotionCondition{
			{
				Id: 270,
				CurrencyAmountInfoList: []model.FirstDepositConditionCurrency{
					{
						AmountRequire:   decimal.NewFromFloat(20),
						Currency:        "USDT",
						PromotionStable: decimal.NewFromInt(6),
					},
					{
						AmountRequire:   decimal.NewFromFloat(100000),
						Currency:        "VND",
						PromotionStable: decimal.NewFromInt(6000),
					},
				},
			},
		},
	}

	lookupFirstDepositPromotionCondition(context.Background(), order, prom)
}

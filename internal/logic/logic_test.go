package logic

import (
	"fmt"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/jinzhu/copier"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"testing"
	"time"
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

func TestDecimal(t *testing.T) {
	totalFlowAmountRequire, _ := decimal.NewFromString("")
	if totalFlowAmountRequire.Equal(decimal.Zero) {
		t.Error("totalFlowAmountRequire is zero")
	} else {
		t.Logf("totalFlowAmountRequire: %+v\n", totalFlowAmountRequire)
	}
}

func TestFunc(t *testing.T) {
	dailyDates := make([]string, 0, 4)
	for i := 1; i <= 4; i++ {
		dailyDates = append(dailyDates, time.Now().AddDate(0, 0, -i).Format("2006-01-02"))
	}

	tasks := make([]QueryTaskResult, 0, 2)
	result1 := QueryTaskResult{
		DepositTaskData: map[int64]*cashFlow.UserDailyDepositStat{
			2: {
				UserId: 2,
				List: map[string]*cashFlow.DailyCurrencyDepositStat{
					"CNY": {
						List: []*cashFlow.DailyDepositStat{
							{
								DailyDate:        dailyDates[1],
								Currency:         "CNY",
								MaxDepositAmount: "100",
							},
							{
								DailyDate:        dailyDates[2],
								Currency:         "CNY",
								MaxDepositAmount: "100",
							},
						},
					},
				},
			},
		},
		BetTaskData: nil,
		Success:     false,
	}
	result2 := QueryTaskResult{
		DepositTaskData: map[int64]*cashFlow.UserDailyDepositStat{
			2: {
				UserId: 2,
				List: map[string]*cashFlow.DailyCurrencyDepositStat{
					"USDT": {
						List: []*cashFlow.DailyDepositStat{
							{
								DailyDate:          dailyDates[1],
								Currency:           "USDT",
								TotalDepositAmount: "1000",
							},
							{
								DailyDate:          dailyDates[2],
								Currency:           "USDT",
								TotalDepositAmount: "1000",
							},
						},
					},
				},
			},
		},
		BetTaskData: nil,
		Success:     false,
	}
	result := QueryTaskResult{DepositTaskData: make(map[int64]*cashFlow.UserDailyDepositStat)}
	tasks = append(tasks, result1, result2)
	for _, r := range tasks {
		for k, v := range r.DepositTaskData {
			if result.DepositTaskData[k] == nil {
				if v != nil && v.List != nil {
					result.DepositTaskData[k] = v
				} else if v.List == nil {
					result.DepositTaskData[k] = &cashFlow.UserDailyDepositStat{
						UserId: k,
						List:   make(map[string]*cashFlow.DailyCurrencyDepositStat),
					}
				}
				continue
			}

			for cur, value := range v.List {
				result.DepositTaskData[k].List[cur] = value
			}
		}
	}

	fmt.Printf("result %+v\n", result.DepositTaskData[2])
}

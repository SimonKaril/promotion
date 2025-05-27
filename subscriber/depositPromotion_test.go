package subscriber

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/logx"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func Test_depositPromCondSorter_SortByTargetCurrency(t *testing.T) {
	traceCtx2 := logx.ContextWithFields(context.Background(), logx.LogField{Key: "trace", Value: trace.TraceID{}.String()})
	logx.WithContext(traceCtx2).Infof("la la la 2")

	// Prepare example data
	conditions := []model.DepositPromotionCondition{
		{
			Id: 1,
			CurrencyAmountInfoList: []model.DepositConditionCurrency{
				{
					Currency:           "USDT",
					AmountRequire:      decimal.NewFromInt(500),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
				{
					Currency:           "CNY",
					AmountRequire:      decimal.NewFromInt(1000),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
			},
		},
		{
			Id: 2,
			CurrencyAmountInfoList: []model.DepositConditionCurrency{
				{
					Currency:           "USDT",
					AmountRequire:      decimal.NewFromInt(300),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
				{
					Currency:           "CNY",
					AmountRequire:      decimal.NewFromInt(1500),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
			},
		},
		{
			Id: 3,
			CurrencyAmountInfoList: []model.DepositConditionCurrency{
				{
					Currency:           "USDT",
					AmountRequire:      decimal.NewFromInt(0),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
				{
					Currency:           "CNY",
					AmountRequire:      decimal.NewFromInt(800),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
			},
		},
		{
			Id: 4,
			CurrencyAmountInfoList: []model.DepositConditionCurrency{
				{
					Currency:           "USDT",
					AmountRequire:      decimal.NewFromInt(510),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
				{
					Currency:           "CNY",
					AmountRequire:      decimal.NewFromInt(1800),
					TotalAmountRequire: decimal.NewFromInt(0),
				},
			},
		},
	}

	// Create the sorter and sort by "USDT"
	sorter := depositPromCondSorter(conditions)
	sorter.SortByTargetCurrency("USDT")

	// Assert the sorted order by checking the IDs
	expectedOrder := []int64{4, 1, 2, 3}

	for i, condition := range sorter {
		assert.Equal(t, expectedOrder[i], condition.Id, "Condition ID is not sorted correctly")
	}

	sorter.SortByTargetCurrency("CNY")
	expectedOrder = []int64{4, 2, 1, 3}
	for i, condition := range sorter {
		assert.Equal(t, expectedOrder[i], condition.Id, "Condition ID is not sorted correctly")
	}
}

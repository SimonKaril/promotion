package subscriber

import (
	"context"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/zeromicro/go-zero/core/logx"
	"sort"
)

type firstDepositPromCondSorter []model.FirstDepositPromotionCondition

func (x firstDepositPromCondSorter) SortByTargetCurrency(currency string) {
	sort.Slice(x, func(i, j int) bool {
		// 货币的配置需要保证一定存在，如果充值订单的货币不在配置中，获取的活动就为nil
		ci := firstDepositConditionCurrencyLocator(x[i].CurrencyAmountInfoList).GetCurrencyInfo(currency)
		cj := firstDepositConditionCurrencyLocator(x[j].CurrencyAmountInfoList).GetCurrencyInfo(currency)

		return ci.AmountRequire.GreaterThan(cj.AmountRequire)
	})
}

type firstDepositConditionCurrencyLocator []model.FirstDepositConditionCurrency

func (x firstDepositConditionCurrencyLocator) GetCurrencyInfo(currency string) *model.FirstDepositConditionCurrency {
	for _, c := range x {
		if c.Currency == currency {
			return &c
		}
	}
	return nil
}

func (p *MQSubHandler) lookupFirstDepositPromotionCondition(ctx context.Context, order *mqMsg.DepositOrder, firstDepositProm *model.FirstDepositPromotion) (*model.FirstDepositPromotionCondition, *model.FirstDepositConditionCurrency, error) {
	// 按照活动条件对应的单比满/总额满金额，倒序排序
	firstDepositPromCondSorter(firstDepositProm.FirstDepositPromotionConditionList).SortByTargetCurrency(order.DepositConfig.Currency)

	for _, condition := range firstDepositProm.FirstDepositPromotionConditionList {
		conditionCurrency := firstDepositConditionCurrencyLocator(condition.CurrencyAmountInfoList).GetCurrencyInfo(order.DepositConfig.Currency)
		logx.WithContext(ctx).Infof("lookupFirstDepositPromotionCondition conditionCurrency: %+v", conditionCurrency)
		if conditionCurrency == nil {
			continue
		}
		if order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire) {
			return &condition, conditionCurrency, nil
		}
	}
	return nil, nil, nil
}

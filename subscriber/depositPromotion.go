package subscriber

import (
	"context"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"sort"
	"time"
)

type depositPromCondSorter []model.DepositPromotionCondition

func (x depositPromCondSorter) SortByTargetCurrency(currency string) {
	sort.Slice(x, func(i, j int) bool {
		// 货币的配置需要保证一定存在，如果充值订单的货币不在配置中，获取的活动就为nil
		ci := depositConditionCurrencyLocator(x[i].CurrencyAmountInfoList).GetCurrencyInfo(currency)
		cj := depositConditionCurrencyLocator(x[j].CurrencyAmountInfoList).GetCurrencyInfo(currency)

		if !ci.AmountRequire.IsZero() {
			return ci.AmountRequire.GreaterThan(cj.AmountRequire)
		}
		return ci.TotalAmountRequire.GreaterThan(cj.TotalAmountRequire)
	})
}

type depositConditionCurrencyLocator []model.DepositConditionCurrency

func (x depositConditionCurrencyLocator) GetCurrencyInfo(currency string) *model.DepositConditionCurrency {
	for i := range x {
		if x[i].Currency == currency {
			return &x[i]
		}
	}
	return nil
}

const (
	// milliSecondsOfOneDay 一天有24*3600*1000 = 86400000毫秒
	milliSecondsOfOneDay = 86400000
)

func (p *MQSubHandler) lookupDepositPromotionCondition(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, timezone string) (*model.DepositPromotionCondition, *model.DepositConditionCurrency, error) {
	// 按照活动条件对应的单比满/总额满金额，倒序排序
	depositPromCondSorter(depositProm.DepositPromotionConditionList).SortByTargetCurrency(order.DepositConfig.Currency)

	for _, condition := range depositProm.DepositPromotionConditionList {
		conditionCurrency := depositConditionCurrencyLocator(condition.CurrencyAmountInfoList).GetCurrencyInfo(order.DepositConfig.Currency)
		if conditionCurrency == nil {
			continue
		}
		ok, err := p.checkDepositPromotionConditionIsOk(ctx, order, depositProm, &condition, conditionCurrency, timezone)
		if err != nil {
			logx.WithContext(ctx).Errorf("checkDepositPromotionConditionIsOk err(%+v)", err)
			return nil, nil, errors.Wrapf(err, "checkDepositPromotionConditionIsOk err")
		}
		if ok {
			return &condition, conditionCurrency, nil
		}
	}
	return nil, nil, nil
}

func (p *MQSubHandler) checkDepositPromotionTimesLimit(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, timezone string) (bool, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	eventStartTime := time.UnixMilli(depositProm.Promotion.EventStart).In(loc)
	orderCreateTime := time.UnixMilli(order.CreateTime).In(loc)

	eventStartMidnight := utils.TruncateToDayByTimezone(eventStartTime)
	orderCreateMidnight := utils.TruncateToDayByTimezone(orderCreateTime)

	daysGap := int32(orderCreateMidnight.Sub(eventStartMidnight).Hours() / 24)

	// 订单创建时间与活动开始时间的 天数 差值
	//daysGap := int32(math.Floor(time.UnixMilli(order.CreateTime).Sub(time.UnixMilli(depositProm.Promotion.EventStart)).Hours())) / 24
	// 对优惠周期进行地板除，计算出当前时间，处于第N个优惠周期内
	n := daysGap / condition.PromotionDateRangeLimit // 4
	// 查出该优惠周期内，该用户触发了该优惠条件的所有交易

	// 第一个周期开始的时间为活动开始时间，之后的周期开始的时间为活动开始自然日00：00+周期限制
	// 周期的截止时间为自然日的24：00+周期限制
	start := eventStartTime
	end := eventStartMidnight.Add(time.Hour * 24 * time.Duration(condition.PromotionDateRangeLimit))
	if n > 0 {
		start = eventStartMidnight.Add(time.Hour * 24 * time.Duration(n*condition.PromotionDateRangeLimit))
		end = eventStartMidnight.Add(time.Hour * 24 * time.Duration((n+1)*condition.PromotionDateRangeLimit))
	}
	transactionList, err := p.svcCtx.Dao.PromotionTransactionDao().List(ctx, model.PromotionTransaction{
		PromotionId: depositProm.PromotionId,
		ConditionId: condition.Id,
		UserId:      order.UserId,
	}, start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return false, errors.Wrapf(err, "list promotion transaction err")
	}
	logx.WithContext(ctx).Infof("checkDepositPromotionTimesLimit transactionList(%+v) condition(%+v)", transactionList, condition)

	return len(transactionList) < int(condition.PromotionTimesLimit), nil
}

func (p *MQSubHandler) checkDepositAmountConditionIsOk(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, conditionCurrency *model.DepositConditionCurrency, timezone string) (bool, error) {
	// isAmountRequire 是否为单笔满
	isAmountRequire := conditionCurrency.AmountRequire.GreaterThan(decimal.Zero)

	// 判断是否满足单笔满的条件
	if isAmountRequire {
		logx.WithContext(ctx).Infof("checkDepositAmountConditionIsOk isAmountRequire order.Amount(%v) conditionCurrency(%+v)", order.Amount, conditionCurrency)
		return order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire), nil
	}

	logx.WithContext(ctx).Infof("checkDepositAmountConditionIsOk LoadLocation %s", timezone)
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	logx.WithContext(ctx).Infof("checkDepositAmountConditionIsOk location %+v", loc)

	eventStartTime := time.UnixMilli(depositProm.Promotion.EventStart).In(loc)
	orderCreateTime := time.UnixMilli(order.CreateTime).In(loc)

	eventStartMidnight := utils.TruncateToDayByTimezone(eventStartTime)
	orderCreateMidnight := utils.TruncateToDayByTimezone(orderCreateTime)
	//PS: 因为找活动的条件就是订单时间在活动时间范围内，所以不需要判断订单时间

	// 判断是否满足充值满的条件
	// 订单创建时间与活动开始时间的 天数 差值
	daysGap := int32(orderCreateMidnight.Sub(eventStartMidnight).Hours() / 24)
	// 对充值满周期进行地板除，计算出当前时间，处于第N个充值满周期内
	n := daysGap / condition.TotalAmountRequireDateRangeLimit
	// 查找用户在 1.订单所在的充值满周期内，2.充值配置符合要求，3.订单状态全部完成，4.会员订单类型 的所有订单金额总和

	// 第一个周期开始的时间为活动开始时间，之后的周期开始的时间为活动开始自然日00：00+周期限制
	// 周期的截止时间为自然日的24：00+周期限制
	start := eventStartTime
	end := eventStartMidnight.Add(time.Hour * 24 * time.Duration(condition.TotalAmountRequireDateRangeLimit))
	if n > 0 {
		start = eventStartMidnight.Add(time.Hour * 24 * time.Duration(n*condition.TotalAmountRequireDateRangeLimit))
		end = eventStartMidnight.Add(time.Hour * 24 * time.Duration((n+1)*condition.TotalAmountRequireDateRangeLimit))
	}

	req := &cashFlow.SumAmountForUserDepositRequest{
		UserId:              order.UserId,
		Currency:            conditionCurrency.Currency,
		DepositConfigIdList: depositProm.DepositConfigIdList,
		CreateTimeStart:     start.UnixMilli(),
		CreateTimeEnd:       end.UnixMilli(),
	}
	logx.Infof("checkDepositAmountConditionIsOk SumAmountForUserDeposit req(%+v)", req)
	sumResp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).SumAmountForUserDeposit(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("SumAmountForUserDeposit err(%+v)", err)
		return false, err
	}
	if sumResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("SumAmountForUserDeposit err(%+v)", sumResp.BaseResp)
		return false, errors.Errorf("SumAmountForUserDeposit err(%+v)", sumResp.BaseResp)
	}
	sum, err := decimal.NewFromString(sumResp.Sum)
	if err != nil {
		logx.WithContext(ctx).Errorf("SumAmountForUserDeposit invalid resp (%+v)", sumResp)
		return false, errors.Errorf("SumAmountForUserDeposit invalid resp (%+v)", sumResp)
	}
	logx.WithContext(ctx).Infof("checkDepositAmountConditionIsOk totalAmountRequire sum(%v) conditionCurrency(%+v)", sum, conditionCurrency)
	return sum.GreaterThanOrEqual(conditionCurrency.TotalAmountRequire), nil
}

func (p *MQSubHandler) checkDepositPromotionConditionIsOk(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, conditionCurrency *model.DepositConditionCurrency, timezone string) (bool, error) {
	// 先判断充值金额是否满足要求
	ok, err := p.checkDepositAmountConditionIsOk(ctx, order, depositProm, condition, conditionCurrency, timezone)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	// 再判断优惠次数限制
	return p.checkDepositPromotionTimesLimit(ctx, order, depositProm, condition, timezone)
}

package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"sort"
	"time"
)

// DepositPromotionHandler 流程中设计到的增改操作，需要做到幂等，后续优化需要考虑分布式一致性
func (p *MQSubHandler) DepositPromotionHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			logx.WithContext(ctx).Errorf("DepositPromotionHandler err(%+v)", err)
			go func() {
				p.retry(TopicDepositPromotion, TopicDepositPromotionDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData mqMsg.CashFlowDepositOrderSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	order := receiveData.Model

	logx.WithContext(ctx).Infof("DepositPromotionHandler receive deposit order(%+v)", order.Id)

	// 只关注用户自行发起的充值订单
	if order.DepositType != int32(cashFlow.DepositType_DepositTypeNormal) || order.AdminId != 0 {
		return nil
	}

	// 确定订单状态均已完成
	if !p.checkDepositOrderSucceed(&order) {
		return nil
	}

	resp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(context.Background(), &users.GetUserInfoByUserIdRequest{UserId: order.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", resp.BaseResp)
		return errors.Errorf("get user info err(%+v)", resp.BaseResp)
	}

	logx.WithContext(ctx).Infof("DepositPromotionHandler GetCompanyDetails %d", resp.User.CompanyId)
	companyResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetCompanyDetails(ctx, &users.GetCompanyDetailsRequest{Id: resp.User.CompanyId})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetCompanyDetails err(%+v)", err)
		return err
	}
	if companyResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", companyResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", companyResp.BaseResp)
	}

	logx.WithContext(ctx).Infof("DepositPromotionHandler GetCompanyDetails resp(%+v)", companyResp)
	err = p.depositPromotion(ctx, resp.User, &order, companyResp.Element.Company.CompanyExtra.Timezone)
	if err != nil {
		logx.WithContext(ctx).Errorf("depositPromotion err(%+v)", err)
		return err
	}

	return nil
}

func (p *MQSubHandler) checkDepositOrderSucceed(order *mqMsg.DepositOrder) bool {
	return order.ProcessStatus == int32(cashFlow.OrderProcessStatus_OrderProcessStatusProcessed)
}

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

func (p *MQSubHandler) getDepositPromotionForOrder(ctx context.Context, order *mqMsg.DepositOrder, companyId int64) (*model.DepositPromotion, error) {
	// todo: 确保某个时间点上对于特定的deposit config最多只有一个充值满活动
	proms, _, err := p.svcCtx.Dao.DepositPromotionDao().List(ctx, db.PromotionFilterScope(
		db.EventTimeScope(order.CreateTime),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeDeposit)),
		db.PromotionCompanyScope(companyId),
		db.DisabledScope(false),
	))
	if err != nil {
		return nil, err
	}
	for _, prom := range proms {
		// 活动有效并且在满足充值配置的限定条件
		if !prom.Promotion.Disabled && utils.SliceHas(prom.DepositConfigIdList, order.DepositConfigId) &&
			utils.SliceHas(prom.Promotion.CurrencyCode, order.DepositConfig.Currency) {
			return &prom, nil
		}
	}
	return nil, nil
}

func (p *MQSubHandler) depositPromotion(ctx context.Context, user *users.User, order *mqMsg.DepositOrder, timezone string) error {
	// 活动只送会员
	if user.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	// 找出符合该笔订单情况的充值活动
	depositProm, err := p.getDepositPromotionForOrder(ctx, order, user.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("getDepositPromotionForOrder err(%+v)", err)
		return err
	}
	// 没有符合的充值活动，则略过
	if depositProm == nil {
		logx.WithContext(ctx).Infof("no matching deposit promotion found, orderId: %v", order.MerchantUniqueOrderId)
		return nil
	}

	// 确定用户创建时间在活动设置区间内，由于优惠活动的设置可能已经发生变更，这里必须要每次进行判断
	if user.CreateTime < depositProm.Promotion.MemberCreateStart || user.CreateTime > depositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("user create time not between deposit promotion config, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
		return nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency, err := p.lookupDepositPromotionCondition(ctx, order, depositProm, timezone)
	if err != nil {
		return err
	}
	if condition == nil {
		logx.WithContext(ctx).Infof("no matching deposit promotion condition found, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
		return nil
	}

	// 计算优惠金额，并且不能超过最大优惠限制
	promAmount := order.Amount.Mul(condition.PromotionPercent.Div(decimal.NewFromInt(100))).Add(conditionCurrency.PromotionStable)
	if conditionCurrency.PromotionMaxLimit.GreaterThan(decimal.Zero) && promAmount.GreaterThan(conditionCurrency.PromotionMaxLimit) {
		promAmount = conditionCurrency.PromotionMaxLimit
	}

	// 不能超过当日优惠最大限
	var promotionLimit map[string]int64
	_ = json.Unmarshal(depositProm.Promotion.DailyPromotionLimit, &promotionLimit)
	if promotionLimit != nil && promotionLimit[order.DepositConfig.Currency] > 0 {
		sum, err := p.sumPromotionDailyAmount(ctx, order.CreateTime, depositProm.PromotionId, conditionCurrency.Currency)
		if err != nil {
			return err
		}
		if sum.Add(promAmount).GreaterThan(decimal.NewFromInt(promotionLimit[order.DepositConfig.Currency])) {
			logx.WithContext(ctx).Infof("Exceed the daily promotion limit, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
			return nil
		}
	}

	promTrans := &model.PromotionTransaction{
		TransactionId:       order.MerchantUniqueOrderId,
		PromotionId:         depositProm.Promotion.Id,
		ConditionId:         condition.Id,
		ConditionCurrencyId: conditionCurrency.Id,
		UserId:              order.UserId,
		Amount:              promAmount,
		Currency:            conditionCurrency.Currency,
		CreateTime:          order.CreateTime,
		Key:                 int32(promotion.PromotionType_PromotionTypeDeposit),
	}

	err = p.svcCtx.Dao.PromotionTransactionDao().Create(ctx, promTrans)
	if err != nil && !utils.IsDuplicateKeyError(err) {
		logx.WithContext(ctx).Errorf("depositPromotion SavePromotionTransaction err(%+v)", err)
		return err
	}
	logx.WithContext(ctx).Infof("depositPromotion SavePromotionTransaction succeed, transactionId: %v", promTrans.TransactionId)

	return p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
		PromTransaction:            promTrans,
		Currency:                   conditionCurrency.Currency,
		UserId:                     order.UserId,
		PromotionAmount:            promAmount,
		PromotionRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeDeposit),
		Promotion:                  &depositProm.Promotion,
		sourceOrderId:              order.Id,
		CashRequireAmountFlow:      order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
	})
}

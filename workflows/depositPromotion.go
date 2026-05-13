package workflows

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

func processPromotion(ctx context.Context, promo *model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (*PromotionReward, error) {
	var record *model.UserJoinRecord
	var err error
	// 主动参与类型活动需要判断是否已经参与
	if promo.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		// 查询活动是否参与并且未完成
		scopes := []db.Scopef{db.CompleteTimeScope(0), db.QuitTimeScope(0), db.PromotionIdScope(promo.Id), db.UserIdScope(user.Id)}
		record, err = svcCtx.Dao.UserJoinRecordDao().Get(ctx, user.Id, scopes...)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logx.WithContext(ctx).Infof("UserJoinRecord not found, promotionId: %d, userId: %d", promo.Id, user.Id)
				return nil, nil
			}
			return nil, err
		}
		if record == nil {
			logx.WithContext(ctx).Infof("UserJoinRecord not found, promotionId: %d, userId: %d", promo.Id, user.Id)
			return nil, nil
		}
	}

	switch promo.Key {
	case int32(promotion.PromotionType_PromotionTypeDeposit):
		deposit, err := svcCtx.Dao.DepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		return applyDepositPromotion(ctx, deposit, user, order, timezone)
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		firstDeposit, err := svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		return applyFirstDepositPromotion(ctx, firstDeposit, user, order, timezone, record)
	}

	logx.WithContext(ctx).Infof("Unknown promotion type, promotionId: %d", promo.Id)

	return nil, nil
}

// acquireLockIfNeeded 主动参与的活动则获取锁
func acquireLockIfNeeded(ctx context.Context, promo *model.Promotion, userId int64) (*redis.RedisLock, error) {

	if promo.Join != promotion.PromotionJoinType_PromotionJoinTypeManual {
		return nil, nil
	}

	lock := svcCtx.RDLSource.PromotionParticipateDL(userId, promo.Id)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire PromotionParticipateDL failed")
	}

	return lock, nil
}

type promotionSorter []model.Promotion

// Sort 游戏活动优先于现金活动，同类型活动按照id正序
func (s promotionSorter) Sort() {
	sort.Slice(s, func(i, j int) bool {
		if s[i].Mode == s[j].Mode {
			return s[i].Id < s[j].Id
		}
		return s[i].Mode > s[j].Mode
	})
}

func checkDepositAmountConditionIsOk(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, conditionCurrency *model.DepositConditionCurrency, timezone string) (bool, error) {
	// isAmountRequire 是否为单笔满
	isAmountRequire := conditionCurrency.AmountRequire.GreaterThan(decimal.Zero)

	// 判断是否满足单笔满的条件
	if isAmountRequire {
		return order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire), nil
	}

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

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
	sum, err := SumAmountForUserDepositActivity(ctx, req)
	if err != nil {
		return false, errors.Wrapf(err, "SumAmountForUserDepositActivity err")
	}

	return sum.GreaterThanOrEqual(conditionCurrency.TotalAmountRequire), nil
}

func checkDepositPromotionTimesLimit(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, timezone string) (bool, error) {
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

	transactionList, err := ListPromotionTransactionActivity(ctx, model.PromotionTransaction{
		PromotionId: depositProm.PromotionId,
		ConditionId: condition.Id,
		UserId:      order.UserId,
	}, start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return false, errors.Wrapf(err, "ListPromotionTransactionActivity err")
	}

	return len(transactionList) < int(condition.PromotionTimesLimit), nil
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

func lookupDepositPromotionCondition(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, timezone string) (*model.DepositPromotionCondition, *model.DepositConditionCurrency, error) {
	// 按照活动条件对应的单比满/总额满金额，倒序排序
	depositPromCondSorter(depositProm.DepositPromotionConditionList).SortByTargetCurrency(order.Currency)

	for _, condition := range depositProm.DepositPromotionConditionList {
		logx.WithContext(ctx).Infof("lookupDepositPromotionCondition order:%+v condition: %+v", order, condition)
		conditionCurrency := depositConditionCurrencyLocator(condition.CurrencyAmountInfoList).GetCurrencyInfo(order.Currency)
		if conditionCurrency == nil {
			continue
		}
		ok, err := checkDepositPromotionConditionIsOk(ctx, order, depositProm, &condition, conditionCurrency, timezone)
		if err != nil {
			return nil, nil, errors.Wrapf(err, "checkDepositPromotionConditionIsOk err")
		}
		if ok {
			return &condition, conditionCurrency, nil
		}
	}
	return nil, nil, nil
}

func checkDepositPromotionConditionIsOk(ctx context.Context, order *mqMsg.DepositOrder, depositProm *model.DepositPromotion, condition *model.DepositPromotionCondition, conditionCurrency *model.DepositConditionCurrency, timezone string) (bool, error) {
	// 先判断充值金额是否满足要求
	ok, err := checkDepositAmountConditionIsOk(ctx, order, depositProm, condition, conditionCurrency, timezone)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	// 再判断优惠次数限制
	return checkDepositPromotionTimesLimit(ctx, order, depositProm, condition, timezone)
}

func grantRewards(ctx context.Context, rewards []PromotionReward, order *mqMsg.DepositOrder, timezone string, orderPrefix string) (*cashFlow.GrantPromotionResponse, error) {
	transactions, userJoinRecords, req := resolveGrantParams(rewards, order, timezone, orderPrefix)

	var resp *cashFlow.GrantPromotionResponse
	var err error

	promotionTransactionDao := svcCtx.Dao.PromotionTransactionDao()
	joinRecordDao := svcCtx.Dao.UserJoinRecordDao()
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			if len(transactions) == 0 {
				return nil
			}
			err = promotionTransactionDao.Create(ctx, transactions...)
			if err != nil {
				return err
			}
			return nil
		},
		func(ctx context.Context) error {
			if len(userJoinRecords) == 0 {
				return nil
			}
			for _, record := range userJoinRecords {
				err = joinRecordDao.Save(ctx, record)
				if err != nil {
					return err
				}
			}
			return nil
		},
		func(ctx context.Context) error {
			resp, err = GrantPromotionBonusActivity(ctx, req)
			return err
		},
	})

	if err != nil {
		return nil, err
	}

	for _, transcation := range transactions {
		logic.PromotionTransactionSync(ctx, svcCtx, *transcation, svcCtx.Kafka)
	}

	return resp, err
}

func applyDepositPromotion(ctx context.Context, depositProm *model.DepositPromotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (*PromotionReward, error) {
	if depositProm == nil {
		return nil, nil
	}
	if !utils.SliceHas(depositProm.DepositConfigIdList, order.DepositConfigId) {
		logx.WithContext(ctx).Infof("DepositConfigIdList not match, promotionId: %d, order: %+v", depositProm.PromotionId, order)
		return nil, nil
	}
	if user.CreateTime < depositProm.Promotion.MemberCreateStart || user.CreateTime > depositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("User create time not match, promotionId: %d, user: %+v", depositProm.PromotionId, user)
		return nil, nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency, err := lookupDepositPromotionCondition(ctx, order, depositProm, timezone)
	if err != nil {
		return nil, err
	}
	if condition == nil {
		logx.WithContext(ctx).Infof("DepositPromotionCondition not found, promotionId: %d, order: %+v", depositProm.PromotionId, order)
		return nil, nil
	}

	// 计算优惠金额，并且不能超过最大优惠限制
	promAmount := order.Amount.Mul(condition.PromotionPercent.Div(decimal.NewFromInt(100))).Add(conditionCurrency.PromotionStable)
	if conditionCurrency.PromotionMaxLimit.GreaterThan(decimal.Zero) && promAmount.GreaterThan(conditionCurrency.PromotionMaxLimit) {
		promAmount = conditionCurrency.PromotionMaxLimit
	}

	// 不能超过当日优惠最大限
	var promotionLimit map[string]int64
	_ = json.Unmarshal(depositProm.Promotion.DailyPromotionLimit, &promotionLimit)
	if promotionLimit != nil && promotionLimit[order.Currency] > 0 {
		sum, err := sumPromotionDailyAmount(ctx, order.CreateTime, depositProm.PromotionId, conditionCurrency.Currency)
		if err != nil {
			return nil, err
		}
		if sum.Add(promAmount).GreaterThan(decimal.NewFromInt(promotionLimit[order.Currency])) {
			logx.WithContext(ctx).Infof("Promotion daily limit exceeded, promotionId: %d, order: %+v", depositProm.PromotionId, order)
			return nil, nil
		}
	}

	orderAmount := order.Amount
	if depositProm.Extra.Data().LimitAmountFlow {
		orderAmount = getDepositPromotionCashAmountForAmountFlow(condition, conditionCurrency, order)
	}

	reward := &PromotionReward{
		PromotionMode:          depositProm.Promotion.Mode,
		Amount:                 promAmount,
		PromotionId:            depositProm.Promotion.Id,
		BonusRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		GameTypeList:           depositProm.Promotion.GameTypeList,
		MergeOrderAmount:       depositProm.Promotion.Mode == promotion.PromotionMode_PromotionModeGame,
		ExtraRequireAmountFlow: orderAmount.Mul(condition.CashRequireAmountFlowMultiplier),
		TransactionId:          order.MerchantUniqueOrderId,
		ConditionId:            condition.Id,
		ConditionCurrencyId:    conditionCurrency.Id,
		UserId:                 order.UserId,
		Currency:               conditionCurrency.Currency,
		PromotionKey:           int32(promotion.PromotionType_PromotionTypeDeposit),
	}
	return reward, nil
}

func getDepositPromotionCashAmountForAmountFlow(condition *model.DepositPromotionCondition, conditionCurrency *model.DepositConditionCurrency, order *mqMsg.DepositOrder) decimal.Decimal {
	if conditionCurrency.PromotionStable.GreaterThan(decimal.Zero) {
		if conditionCurrency.TotalAmountRequire.GreaterThan(decimal.Zero) {
			return conditionCurrency.TotalAmountRequire
		}
		if conditionCurrency.AmountRequire.GreaterThan(decimal.Zero) && order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire) {
			return conditionCurrency.AmountRequire
		}
		return order.Amount
	}

	maxAmount := conditionCurrency.PromotionMaxLimit.Div(condition.PromotionPercent.Div(decimal.NewFromInt(100)))
	amount := order.Amount
	if maxAmount.LessThanOrEqual(amount) {
		amount = maxAmount
	}
	return amount
}

func applyFirstDepositPromotion(ctx context.Context, firstDepositProm *model.FirstDepositPromotion, user *users.User, order *mqMsg.DepositOrder, timezone string, joinRecord *model.UserJoinRecord) (*PromotionReward, error) {
	// 没有符合的充值活动，则略过
	if firstDepositProm == nil {
		return nil, nil
	}
	if !utils.SliceHas(firstDepositProm.DepositConfigIdList, order.DepositConfigId) {
		logx.WithContext(ctx).Infof("DepositConfigIdList not match, promotionId: %d, order: %+v", firstDepositProm.PromotionId, order)
		return nil, nil
	}

	// 确定用户创建时间在活动设置区间内，由于优惠活动的设置可能已经发生变更，这里必须要每次进行判断
	if user.CreateTime < firstDepositProm.Promotion.MemberCreateStart || user.CreateTime > firstDepositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("User create time not match, promotionId: %d, user: %+v", firstDepositProm.PromotionId, user)
		return nil, nil
	}

	// 判断是否完成参与的首充活动
	list, err := svcCtx.Dao.PromotionTransactionDao().List(ctx, model.PromotionTransaction{
		PromotionId: firstDepositProm.PromotionId,
		UserId:      order.UserId,
	}, firstDepositProm.Promotion.EventStart, firstDepositProm.Promotion.EventEnd)
	if err != nil {
		return nil, err
	}

	// 活动已经发放完成，则只记录参与完成状态
	var reward PromotionReward
	if (!firstDepositProm.Promotion.RequireEveryCurrency && len(list) > 0) ||
		(firstDepositProm.Promotion.RequireEveryCurrency && len(list) >= len(firstDepositProm.FirstDepositPromotionConditionList[0].CurrencyAmountInfoList)) {
		reward.UserJoinRecord = joinRecord
		return &reward, nil
	}

	var currency string

	// 多币种完成
	if firstDepositProm.Promotion.RequireEveryCurrency {
		// 只有在多币种首笔订单条件下，才会赋值currency用于后续判断该币种下的首次充值订单
		currency = order.Currency
		// 判断是否是最后一笔订单
		// 如果是最后一笔订单，则需要更新参与完成状态
		// 如果不是最后一笔订单，则不需要更新参与完成状态
		// 由于transaction订单在这里之后才生成，所以这里统计的订单数量会少1
		if len(list) >= len(firstDepositProm.FirstDepositPromotionConditionList[0].CurrencyAmountInfoList)-1 {
			reward.UserJoinRecord = joinRecord
		}
	} else if len(list) == 0 { // 单币种需要更新参与完成状态，同样这里订单数量会少1
		reward.UserJoinRecord = joinRecord
	}

	// 该笔订单必须是用户自注册以来该币种的第一笔充值订单
	orderResp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GetFirstDepositOrder(ctx, &cashFlow.GetFirstDepositOrderRequest{
		UserId:   order.UserId,
		Currency: currency,
	})
	if err != nil {
		return nil, err
	}
	if orderResp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
	}
	if orderResp.DepositOrder.Id != order.Id {
		logx.WithContext(ctx).Infof("Not first deposit order, promotionId: %d, order: %+v", firstDepositProm.PromotionId, order)
		return nil, nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency := lookupFirstDepositPromotionCondition(ctx, order, firstDepositProm)
	if condition == nil {
		logx.WithContext(ctx).Infof("FirstDepositPromotionCondition not found, promotionId: %d, order: %+v", firstDepositProm.PromotionId, order)
		return nil, nil
	}

	// 计算优惠金额，并且不能超过最大优惠限制
	promAmount := order.Amount.Mul(condition.PromotionPercent.Div(decimal.NewFromInt(100))).Add(conditionCurrency.PromotionStable)
	if conditionCurrency.PromotionMaxLimit.GreaterThan(decimal.Zero) && promAmount.GreaterThan(conditionCurrency.PromotionMaxLimit) {
		promAmount = conditionCurrency.PromotionMaxLimit
	}

	orderAmount := order.Amount
	if firstDepositProm.Extra.Data().LimitAmountFlow {
		orderAmount = getFirstPromotionCashAmountForAmountFlow(condition, conditionCurrency, order)
	}

	reward.PromotionMode = firstDepositProm.Promotion.Mode
	reward.Amount = promAmount
	reward.PromotionId = firstDepositProm.Promotion.Id
	reward.BonusRequireAmountFlow = promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier)
	reward.GameTypeList = firstDepositProm.Promotion.GameTypeList
	reward.MergeOrderAmount = firstDepositProm.Promotion.Mode == promotion.PromotionMode_PromotionModeGame
	reward.ExtraRequireAmountFlow = orderAmount.Mul(condition.CashRequireAmountFlowMultiplier)
	reward.TransactionId = order.MerchantUniqueOrderId
	reward.ConditionId = condition.Id
	reward.ConditionCurrencyId = conditionCurrency.Id
	reward.UserId = order.UserId
	reward.Currency = conditionCurrency.Currency
	reward.PromotionKey = int32(promotion.PromotionType_PromotionTypeFirstDeposit)

	return &reward, nil
}

func getFirstPromotionCashAmountForAmountFlow(condition *model.FirstDepositPromotionCondition, conditionCurrency *model.FirstDepositConditionCurrency, order *mqMsg.DepositOrder) decimal.Decimal {
	if conditionCurrency.PromotionStable.GreaterThan(decimal.Zero) {
		if conditionCurrency.AmountRequire.GreaterThan(decimal.Zero) && order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire) {
			return conditionCurrency.AmountRequire
		}
		return order.Amount
	}

	maxAmount := conditionCurrency.PromotionMaxLimit.Div(condition.PromotionPercent.Div(decimal.NewFromInt(100)))
	amount := order.Amount
	if maxAmount.LessThanOrEqual(amount) {
		amount = maxAmount
	}
	return amount
}

func lookupFirstDepositPromotionCondition(ctx context.Context, order *mqMsg.DepositOrder, firstDepositProm *model.FirstDepositPromotion) (*model.FirstDepositPromotionCondition, *model.FirstDepositConditionCurrency) {
	// 按照活动条件对应的单比满/总额满金额，倒序排序
	firstDepositPromCondSorter(firstDepositProm.FirstDepositPromotionConditionList).SortByTargetCurrency(order.Currency)

	for _, condition := range firstDepositProm.FirstDepositPromotionConditionList {
		conditionCurrency := firstDepositConditionCurrencyLocator(condition.CurrencyAmountInfoList).GetCurrencyInfo(order.Currency)
		logx.WithContext(ctx).Infof("lookupFirstDepositPromotionCondition order:%+v condition: %+v", condition)
		if conditionCurrency == nil {
			continue
		}
		if order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire) {
			return &condition, conditionCurrency
		}
	}
	return nil, nil
}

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

func sumPromotionDailyAmount(ctx context.Context, orderCreateTime, promotionId int64, currency string) (decimal.Decimal, error) {
	y, m, d := time.UnixMilli(orderCreateTime).Date()
	// 订单创建时间的当天零点
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	// 当天零点至次日零点这一天内的优惠发放总额
	sum, err := svcCtx.Dao.PromotionTransactionDao().Sum(ctx, model.PromotionTransaction{PromotionId: promotionId, Currency: currency}, today.UnixMilli(), today.Add(time.Hour*24).UnixMilli())
	if err != nil {
		return sum, err
	}
	return sum, err
}

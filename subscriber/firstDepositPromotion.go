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
)

// FirstDepositPromotionHandler 流程中设计到的增改操作，需要做到幂等，后续优化需要考虑分布式一致性
func (p *MQSubHandler) FirstDepositPromotionHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(TopicFirstDepositPromotion, TopicFirstDepositPromotionDied, event, err)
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

	logx.WithContext(ctx).Infof("FirstDepositPromotionHandler receive deposit order(%+v)", order.Id)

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

	err = p.firstDepositPromotion(ctx, resp.User, &order)
	if err != nil {
		logx.WithContext(ctx).Errorf("firstDepositPromotion err(%+v)", err)
		return err
	}

	return nil
}

func (p *MQSubHandler) getFirstDepositPromotionForOrder(ctx context.Context, order *mqMsg.DepositOrder, companyId int64) (*model.FirstDepositPromotion, error) {
	proms, _, err := p.svcCtx.Dao.FirstDepositPromotionDao().List(ctx, db.PromotionFilterScope(
		db.EventTimeScope(order.CreateTime),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeFirstDeposit)),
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
		if order.Amount.GreaterThanOrEqual(conditionCurrency.AmountRequire) {
			return &condition, conditionCurrency, nil
		}
	}
	return nil, nil, nil
}

func (p *MQSubHandler) firstDepositPromotion(ctx context.Context, user *users.User, order *mqMsg.DepositOrder) (err error) {
	// 活动只送会员
	if user.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	// 找出符合该笔订单情况的首存活动
	firstDepositProm, err := p.getFirstDepositPromotionForOrder(ctx, order, user.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("getFirstDepositPromtionForOrder err(%+v)", err)
		return err
	}
	// 没有符合的充值活动，则略过
	if firstDepositProm == nil {
		logx.WithContext(ctx).Infof("no match first deposit promotion found, orderId: %v", order.Id)
		return nil
	}

	// 确定用户创建时间在活动设置区间内，由于优惠活动的设置可能已经发生变更，这里必须要每次进行判断
	if user.CreateTime < firstDepositProm.Promotion.MemberCreateStart || user.CreateTime > firstDepositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("user create time not between deposit promotion config, orderId: %v, firstDepositPromotionId: %v", order.MerchantUniqueOrderId, firstDepositProm.Id)
		return nil
	}

	// 该笔订单必须是用户自注册以来该币种的第一笔充值订单
	orderResp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).GetFirstDepositOrder(ctx, &cashFlow.GetFirstDepositOrderRequest{
		UserId:   order.UserId,
		Currency: order.DepositConfig.Currency,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetFirstDepositOrder err(%+v)", err)
		return err
	}
	if orderResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
		return errors.Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
	}
	if orderResp.DepositOrder.Id != order.Id {
		logx.WithContext(ctx).Errorf("this is not the first deposit order, so skip the first deposit promoition caculation, orderId: %v", order.Id)
		return nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency, err := p.lookupFirstDepositPromotionCondition(ctx, order, firstDepositProm)
	if err != nil {
		logx.WithContext(ctx).Errorf("lookupFirstDepositPromotionCondition err(%+v)", err)
		return err
	}
	if condition == nil {
		logx.WithContext(ctx).Infof("not matching first deposit promotion condition found, orderId: %v, firstDepositPromotionId: %v", order.Id, firstDepositProm.Id)
		return nil
	}

	// 计算优惠金额，并且不能超过最大优惠限制
	promAmount := order.Amount.Mul(condition.PromotionPercent.Div(decimal.NewFromInt(100))).Add(conditionCurrency.PromotionStable)
	if conditionCurrency.PromotionMaxLimit.GreaterThan(decimal.Zero) && promAmount.GreaterThan(conditionCurrency.PromotionMaxLimit) {
		promAmount = conditionCurrency.PromotionMaxLimit
	}

	promTrans := &model.PromotionTransaction{
		TransactionId:       order.MerchantUniqueOrderId,
		PromotionId:         firstDepositProm.Promotion.Id,
		ConditionId:         condition.Id,
		ConditionCurrencyId: conditionCurrency.Id,
		UserId:              order.UserId,
		Amount:              promAmount,
		Currency:            conditionCurrency.Currency,
		CreateTime:          order.CreateTime,
		Key:                 int32(promotion.PromotionType_PromotionTypeFirstDeposit),
	}

	err = p.svcCtx.Dao.PromotionTransactionDao().Create(ctx, promTrans)
	if err != nil && !utils.IsDuplicateKeyError(err) {
		logx.WithContext(ctx).Errorf("firstDepositPromotion SavePromotionTransaction err(%+v)", err)
		return err
	}
	logx.WithContext(ctx).Infof("firstDepositPromotion SavePromotionTransaction succeed, transactionId: %v", promTrans.TransactionId)

	return p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
		PromTransaction:            promTrans,
		Currency:                   conditionCurrency.Currency,
		UserId:                     order.UserId,
		PromotionAmount:            promAmount,
		PromotionRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeFirstDeposit),
		Promotion:                  &firstDepositProm.Promotion,
		sourceOrderId:              order.Id,
		CashRequireAmountFlow:      order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
	})
}

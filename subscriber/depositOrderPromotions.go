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
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"sort"
	"time"
)

func (p *MQSubHandler) DepositOrderPromotionsHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			logx.WithContext(ctx).Errorf("DepositOrderPromotionsHandler err(%+v)", err)
			go func() {
				p.retry(TopicDepositOrderPromotions, TopicDepositOrderPromotionsDied, event, err)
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

	logx.WithContext(ctx).Infof("DepositOrderPromotionsHandler receives deposit order(%+v)", order.Id)

	// 只关注已经处理通过的会员的充值订单
	if !p.isReadyNormalOrder(&order) {
		return nil
	}

	userResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(context.Background(), &users.GetUserInfoByUserIdRequest{UserId: order.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if userResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", userResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", userResp.BaseResp)
	}

	if userResp.User.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	logx.WithContext(ctx).Infof("DepositOrderPromotionsHandler GetCompanyDetails %d", userResp.User.CompanyId)
	companyResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetCompanyDetails(ctx, &users.GetCompanyDetailsRequest{Id: userResp.User.CompanyId})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetCompanyDetails err(%+v)", err)
		return err
	}
	if companyResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get company info err(%+v)", companyResp.BaseResp)
		return errors.Errorf("get company info err(%+v)", companyResp.BaseResp)
	}

	// todo get promotion rewards
	err = p.applyEligiblePromotions(ctx, userResp.User, companyResp.Element.Company, &order)
	if err != nil {
		return err
	}

	// todo converts promotion rewards to cashflow request and callback to cashflow service for deposits.

	return nil
}

func (p *MQSubHandler) isReadyNormalOrder(order *mqMsg.DepositOrder) bool {
	if order.DepositType != int32(cashFlow.DepositType_DepositTypeNormal) || order.AdminId != 0 {
		return false
	}
	// todo update process status to ready pending cashflow update
	return order.ProcessStatus == int32(cashFlow.OrderProcessStatus_OrderProcessStatusProcessed)
}

// todo 临时封装的对象 主要用于对接兼容cashflow的接口入参
type PromotionReward struct {
	WalletType             int32
	Amount                 decimal.Decimal
	PromotionId            int64
	BonusRequireAmountFlow decimal.Decimal
	GameTypeList           []model.GameType
	MergeOrderAmount       bool
	ExtraRequireAmountFlow decimal.Decimal
	TransactionId          string
}

func (p *MQSubHandler) applyEligiblePromotions(ctx context.Context, user *users.User, company *users.Company, order *mqMsg.DepositOrder) error {
	// 这里只获取订单创建时间的充值和首充活动
	promotions, err := p.listAvailablePromotions(ctx, user, order)
	if err != nil {
		return err
	}

	var rewards []PromotionReward
	var locks []*redis.RedisLock
	defer func() {
		for _, l := range locks {
			p.unlockPromotion(ctx, l)
		}
	}()

	for _, promo := range promotions {
		lock, err := p.acquireLockIfNeeded(ctx, &promo, user)
		if err != nil {
			return err
		}
		if lock != nil {
			locks = append(locks, lock)
		}
		// 适用活动
		reward, err := p.processPromotion(ctx, &promo, user, order, company.CompanyExtra.Timezone)
		if err != nil {
			return err
		}
		// 未触发奖励则跳过
		if reward == nil {
			continue
		}
		// 添加活动触发的奖励
		rewards = append(rewards, *reward)
		// 如果是游戏活动，则只触发一次，并且标记合并订单金额
		if promo.Mode == int32(promotion.PromotionMode_PromotionModeGame) {
			reward.MergeOrderAmount = true
			rewards = []PromotionReward{*reward}
			break
		}
	}

	// todo converts promotion rewards to cashflow request and callback to cashflow service for deposits.

	return nil
}

type PromotionSorter []model.Promotion

// Sort 游戏活动优先于现金活动，同类型活动按照id正序
func (s PromotionSorter) Sort() {
	sort.Slice(s, func(i, j int) bool {
		if s[i].Mode == s[j].Mode {
			return s[i].Id < s[j].Id
		}
		return s[i].Mode > s[j].Mode
	})
}

func (p *MQSubHandler) listAvailablePromotions(ctx context.Context, user *users.User, order *mqMsg.DepositOrder) ([]model.Promotion, error) {
	promotions, _, err := p.svcCtx.Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(user.CompanyId),
		db.EventTimeScope(order.CreateTime),
		db.DisabledScope(false),
		db.PromotionKeyInScope([]int32{int32(promotion.PromotionType_PromotionTypeDeposit), int32(promotion.PromotionType_PromotionTypeFirstDeposit)}))
	if err != nil {
		return nil, err
	}

	PromotionSorter(promotions).Sort()

	return promotions, nil

}

// acquireLockIfNeeded 主动参与的活动则获取锁
func (p *MQSubHandler) acquireLockIfNeeded(ctx context.Context, promo *model.Promotion, user *users.User) (*redis.RedisLock, error) {

	if promo.JoinType != int32(promotion.PromotionJoinType_PromotionJoinTypeManual) {
		return nil, nil
	}

	lock := p.svcCtx.RDLSource.PromotionParticipateDL(user.Id, promo.Id)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion PromotionParticipateDL err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire PromotionParticipateDL failed")
	}

	return lock, nil
}

func (p *MQSubHandler) unlockPromotion(ctx context.Context, lock *redis.RedisLock) {
	if lock != nil {
		_, err := lock.ReleaseCtx(context.WithoutCancel(ctx))
		logx.WithContext(ctx).Errorf("PromotionParticipateDL release err: %+v", err)
	}
}

func (p *MQSubHandler) processPromotion(ctx context.Context, promo *model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (*PromotionReward, error) {
	// 主动参与类型活动需要判断是否已经参与
	if promo.JoinType == int32(promotion.PromotionJoinType_PromotionJoinTypeManual) {
		// 查询活动是否参与并且未完成
		scopes := []db.Scopef{db.CompleteTimeScope(0), db.QuitTimeScope(0), db.PromotionIdScope(promo.Id), db.UserIdScope(user.Id)}
		records, err := p.svcCtx.Dao.UserJoinRecordDao().Records(ctx, user.Id, scopes...)
		if err != nil {
			return nil, err
		}
		if len(records) <= 0 {
			return nil, nil
		}
	}
	return p.evaluatePromotionReward(ctx, *promo, user, order, timezone)
}

func (p *MQSubHandler) evaluatePromotionReward(ctx context.Context, promo model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (reward *PromotionReward, err error) {
	switch promo.Key {
	case int32(promotion.PromotionType_PromotionTypeDeposit):
		//如果有任意一笔当前活动的优惠金记录，则已领取了奖励
		deposit, err := p.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		reward, err = p.applyDepositPromotion(ctx, deposit, user, order, timezone)
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 是否有每笔订单
		firstDeposit, err := p.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		reward, err = p.applyFirstDepositPromotion(ctx, firstDeposit, user, order, timezone)
	}
	return
}

func (p *MQSubHandler) applyDepositPromotion(ctx context.Context, depositProm *model.DepositPromotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (*PromotionReward, error) {
	if depositProm == nil {
		logx.WithContext(ctx).Infof("no matching deposit promotion found, orderId: %v", order.MerchantUniqueOrderId)
		return nil, nil
	}
	if !p.isValidDepositConfig(order, depositProm.DepositConfigIdList) {
		logx.WithContext(ctx).Infof("invalid deposit config, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
		return nil, nil
	}
	if user.CreateTime < depositProm.Promotion.MemberCreateStart || user.CreateTime > depositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("user create time not between deposit promotion config, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
		return nil, nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency, err := p.lookupDepositPromotionCondition(ctx, order, depositProm, timezone)
	if err != nil {
		return nil, err
	}
	if condition == nil {
		logx.WithContext(ctx).Infof("no matching deposit promotion condition found, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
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
	if promotionLimit != nil && promotionLimit[order.DepositConfig.Currency] > 0 {
		sum, err := p.sumPromotionDailyAmount(ctx, order.CreateTime, depositProm.PromotionId, conditionCurrency.Currency)
		if err != nil {
			return nil, err
		}
		if sum.Add(promAmount).GreaterThan(decimal.NewFromInt(promotionLimit[order.DepositConfig.Currency])) {
			logx.WithContext(ctx).Infof("Exceed the daily promotion limit, orderId: %v, depositPromotionId: %v", order.MerchantUniqueOrderId, depositProm.Id)
			return nil, nil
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
		return nil, err
	}
	logx.WithContext(ctx).Infof("depositPromotion SavePromotionTransaction succeed, transactionId: %v", promTrans.TransactionId)

	reward := &PromotionReward{
		WalletType:             depositProm.Promotion.Mode,
		Amount:                 promAmount,
		PromotionId:            depositProm.Promotion.Id,
		BonusRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		GameTypeList:           depositProm.Promotion.GameTypeList,
		ExtraRequireAmountFlow: order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
		TransactionId:          order.MerchantUniqueOrderId,
	}
	return reward, nil
}

func (p *MQSubHandler) applyFirstDepositPromotion(ctx context.Context, firstDepositProm *model.FirstDepositPromotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (*PromotionReward, error) {
	// 没有符合的充值活动，则略过
	if firstDepositProm == nil {
		logx.WithContext(ctx).Infof("no match first deposit promotion found, orderId: %v", order.Id)
		return nil, nil
	}
	if !p.isValidDepositConfig(order, firstDepositProm.DepositConfigIdList) {
		logx.WithContext(ctx).Infof("invalid deposit config, orderId: %v, firstDepositPromotionId: %v", order.Id, firstDepositProm.Id)
		return nil, nil
	}

	// 确定用户创建时间在活动设置区间内，由于优惠活动的设置可能已经发生变更，这里必须要每次进行判断
	if user.CreateTime < firstDepositProm.Promotion.MemberCreateStart || user.CreateTime > firstDepositProm.Promotion.MemberCreateEnd {
		logx.WithContext(ctx).Infof("user create time not between deposit promotion config, orderId: %v, firstDepositPromotionId: %v", order.MerchantUniqueOrderId, firstDepositProm.Id)
		return nil, nil
	}

	// 该笔订单必须是用户自注册以来该币种的第一笔充值订单
	orderResp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).GetFirstDepositOrder(ctx, &cashFlow.GetFirstDepositOrderRequest{
		UserId:   order.UserId,
		Currency: order.DepositConfig.Currency,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetFirstDepositOrder err(%+v)", err)
		return nil, err
	}
	if orderResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
		return nil, errors.Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
	}
	if orderResp.DepositOrder.Id != order.Id {
		logx.WithContext(ctx).Errorf("this is not the first deposit order, so skip the first deposit promoition caculation, orderId: %v", order.Id)
		return nil, nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency, err := p.lookupFirstDepositPromotionCondition(ctx, order, firstDepositProm)
	if err != nil {
		logx.WithContext(ctx).Errorf("lookupFirstDepositPromotionCondition err(%+v)", err)
		return nil, err
	}
	if condition == nil {
		logx.WithContext(ctx).Infof("not matching first deposit promotion condition found, orderId: %v, firstDepositPromotionId: %v", order.Id, firstDepositProm.Id)
		return nil, nil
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
		return nil, err
	}
	logx.WithContext(ctx).Infof("firstDepositPromotion SavePromotionTransaction succeed, transactionId: %v", promTrans.TransactionId)

	reward := &PromotionReward{
		WalletType:             firstDepositProm.Promotion.Mode,
		Amount:                 promAmount,
		PromotionId:            firstDepositProm.Promotion.Id,
		BonusRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		GameTypeList:           firstDepositProm.Promotion.GameTypeList,
		ExtraRequireAmountFlow: order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
		TransactionId:          order.MerchantUniqueOrderId,
	}
	return reward, nil
}

func (p *MQSubHandler) isValidDepositConfig(order *mqMsg.DepositOrder, depositConfigs []int64) bool {
	return utils.SliceHas(depositConfigs, order.DepositConfigId)
}

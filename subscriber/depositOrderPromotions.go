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

	err = p.applyEligiblePromotions(ctx, userResp.User, companyResp.Element.Company, &order)
	if err != nil {
		return err
	}

	return nil
}

func (p *MQSubHandler) isReadyNormalOrder(order *mqMsg.DepositOrder) bool {
	if order.DepositType != int32(cashFlow.DepositType_DepositTypeNormal) || order.AdminId != 0 {
		return false
	}
	return order.ProcessStatus == int32(cashFlow.OrderProcessStatus_OrderProcessStatusProcessed) && order.DepositStatus == int32(cashFlow.OrderDepositStatus_OrderDepositStatusReady)
}

// todo 临时封装的对象 主要用于对接兼容cashflow的接口入参, promotionTransaction入参以及userJoinRecord入参
type PromotionReward struct {
	PromotionMode          promotion.PromotionMode
	Amount                 decimal.Decimal
	PromotionId            int64
	BonusRequireAmountFlow decimal.Decimal
	GameTypeList           []model.GameType
	MergeOrderAmount       bool
	ExtraRequireAmountFlow decimal.Decimal
	TransactionId          string
	ConditionId            int64
	ConditionCurrencyId    int64
	UserId                 int64
	Currency               string
	PromotionKey           int32
	UserJoinRecord         *model.UserJoinRecord
}

func (r *PromotionReward) ToCashFlowPromotionInfo() *cashFlow.PromotionInfo {
	gameTypes := make([]*cashFlow.GameType, 0, len(r.GameTypeList))
	for _, t := range r.GameTypeList {
		gameTypes = append(gameTypes, &cashFlow.GameType{
			Type:    t.Type,
			SubType: t.SubType,
		})
	}
	return &cashFlow.PromotionInfo{
		WalletType:                 r.PromotionModeToWalletType(),
		Amount:                     r.Amount.String(),
		PromotionId:                r.PromotionId,
		RequireAmountFlow:          r.BonusRequireAmountFlow.String(),
		GameTypeList:               gameTypes,
		MergeDeposit:               r.MergeOrderAmount,
		CashExtraRequireAmountFlow: r.ExtraRequireAmountFlow.String(),
	}
}

func (r *PromotionReward) PromotionModeToWalletType() cashFlow.WalletType {
	switch r.PromotionMode {
	case promotion.PromotionMode_PromotionModeCash:
		return cashFlow.WalletType_WalletTypeCash
	case promotion.PromotionMode_PromotionModeGame:
		return cashFlow.WalletType_WalletTypePromotion
	default:
		return cashFlow.WalletType_WalletTypeUnknown
	}
}

func (r *PromotionReward) ToPromotionTransaction() *model.PromotionTransaction {
	return &model.PromotionTransaction{
		TransactionId:       r.TransactionId,
		PromotionId:         r.PromotionId,
		ConditionId:         r.ConditionId,
		ConditionCurrencyId: r.ConditionCurrencyId,
		UserId:              r.UserId,
		Amount:              r.Amount,
		Currency:            r.Currency,
		Key:                 r.PromotionKey,
	}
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
		reward.TransactionId = order.MerchantUniqueOrderId
		rewards = append(rewards, *reward)
		// 如果是游戏活动，则只触发一次，并且标记合并订单金额
		if promo.Mode == promotion.PromotionMode_PromotionModeGame {
			rewards = []PromotionReward{*reward}
			break
		}
	}

	return p.grantRewards(ctx, rewards, order)
}

func (p *MQSubHandler) grantRewards(ctx context.Context, rewards []PromotionReward, order *mqMsg.DepositOrder) error {
	transactions, userJoinRecords, req := p.resolveParams(rewards, order)

	promotionTransactionDao := p.svcCtx.Dao.PromotionTransactionDao()
	joinRecordDao := p.svcCtx.Dao.UserJoinRecordDao()
	err := p.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err := promotionTransactionDao.Create(ctx, transactions...)
			if err != nil {
				logx.WithContext(ctx).Errorf("CreateAdminDepositOrderLogic.CreateAdminDepositOrder Save error: %+v", err)
				return err
			}
			return nil
		},
		func() error {
			for _, record := range userJoinRecords {
				err := joinRecordDao.Save(ctx, record)
				if err != nil {
					logx.WithContext(ctx).Errorf("CreateAdminDepositOrderLogic.CreateAdminDepositOrder Save error: %+v", err)
					return err
				}
			}
			return nil
		},
		func() error {
			resp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).CompleteDepositOrder(ctx, req)
			if err != nil {
				return err
			}
			if resp.BaseResp.Code != svcErr.Success {
				return errors.Errorf("DepositOrderPromotions err(%+v)", resp.BaseResp)
			}

			return nil
		},
	}, promotionTransactionDao, joinRecordDao)
	if err != nil {
		return err
	}
	return nil
}

func (p *MQSubHandler) resolveParams(rewards []PromotionReward, order *mqMsg.DepositOrder) ([]*model.PromotionTransaction, []*model.UserJoinRecord, *cashFlow.CompleteDepositOrderRequest) {
	transactions := make([]*model.PromotionTransaction, 0, len(rewards))
	userJoinRecords := make([]*model.UserJoinRecord, 0, len(rewards))
	promotionInfoList := make([]*cashFlow.PromotionInfo, 0, len(rewards))
	for _, reward := range rewards {
		txn := reward.ToPromotionTransaction()
		transactions = append(transactions, txn)
		if reward.UserJoinRecord != nil {
			reward.UserJoinRecord.CompleteTime = order.CreateTime
			userJoinRecords = append(userJoinRecords, reward.UserJoinRecord)
		}
		promotionInfo := reward.ToCashFlowPromotionInfo()
		promotionInfo.TransactionId = txn.GetUniqueKey()
		promotionInfoList = append(promotionInfoList, promotionInfo)
	}
	req := &cashFlow.CompleteDepositOrderRequest{
		MerchantUniqueOrderId: order.MerchantUniqueOrderId,
		PromotionList:         promotionInfoList,
	}
	return transactions, userJoinRecords, req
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

	if promo.JoinType != promotion.PromotionJoinType_PromotionJoinTypeManual {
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

func (p *MQSubHandler) processPromotion(ctx context.Context, promo *model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (reward *PromotionReward, err error) {
	var record *model.UserJoinRecord
	// 主动参与类型活动需要判断是否已经参与
	if promo.JoinType == promotion.PromotionJoinType_PromotionJoinTypeManual {
		// 查询活动是否参与并且未完成
		scopes := []db.Scopef{db.CompleteTimeScope(0), db.QuitTimeScope(0), db.PromotionIdScope(promo.Id), db.UserIdScope(user.Id)}
		record, err = p.svcCtx.Dao.UserJoinRecordDao().Get(ctx, user.Id, scopes...)
		if err != nil {
			return nil, err
		}
		if record == nil {
			return nil, nil
		}
	}
	reward, err = p.evaluatePromotionReward(ctx, *promo, user, order, timezone, record)

	return
}

func (p *MQSubHandler) evaluatePromotionReward(ctx context.Context, promo model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string, joinRecord *model.UserJoinRecord) (reward *PromotionReward, err error) {
	switch promo.Key {
	case int32(promotion.PromotionType_PromotionTypeDeposit):
		deposit, err := p.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		reward, err = p.applyDepositPromotion(ctx, deposit, user, order, timezone)
		// 充值活动没有完成状态
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 是否有每笔订单
		firstDeposit, err := p.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(ctx, promo.Id)
		if err != nil {
			return nil, err
		}
		reward, err = p.applyFirstDepositPromotion(ctx, firstDeposit, user, order, timezone)
		if err != nil {
			return nil, err
		}
		// 如果没有触发奖励或者没有参与记录，不需要更新参与完成状态直接返回
		if reward == nil || joinRecord == nil {
			return reward, nil
		}
		// 1. 如果是单币种完成则更新参与完成状态
		// 2. 如果是多币种完成，需要判断是否是最后一笔订单
		if !firstDeposit.Promotion.RequireEveryCurrency {
			reward.UserJoinRecord = joinRecord
			return reward, nil
		}
		// 判断是否完成参与的首充活动
		list, err := p.svcCtx.Dao.PromotionTransactionDao().List(ctx, model.PromotionTransaction{
			PromotionId: firstDeposit.PromotionId,
			UserId:      order.UserId,
		}, firstDeposit.Promotion.EventStart, firstDeposit.Promotion.EventEnd)
		if err != nil {
			return nil, err
		}

		if len(list) == len(firstDeposit.Promotion.DailyPromotionLimit)-1 {
			reward.UserJoinRecord = joinRecord
		}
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

	reward := &PromotionReward{
		PromotionMode:          depositProm.Promotion.Mode,
		Amount:                 promAmount,
		PromotionId:            depositProm.Promotion.Id,
		BonusRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		GameTypeList:           depositProm.Promotion.GameTypeList,
		MergeOrderAmount:       depositProm.Promotion.Mode == promotion.PromotionMode_PromotionModeGame,
		ExtraRequireAmountFlow: order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
		TransactionId:          order.MerchantUniqueOrderId,
		ConditionId:            condition.Id,
		ConditionCurrencyId:    conditionCurrency.Id,
		UserId:                 order.UserId,
		Currency:               conditionCurrency.Currency,
		PromotionKey:           int32(promotion.PromotionType_PromotionTypeDeposit),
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

	reward := &PromotionReward{
		PromotionMode:          firstDepositProm.Promotion.Mode,
		Amount:                 promAmount,
		PromotionId:            firstDepositProm.Promotion.Id,
		BonusRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
		GameTypeList:           firstDepositProm.Promotion.GameTypeList,
		MergeOrderAmount:       firstDepositProm.Promotion.Mode == promotion.PromotionMode_PromotionModeGame,
		ExtraRequireAmountFlow: order.Amount.Mul(condition.CashRequireAmountFlowMultiplier),
		TransactionId:          order.MerchantUniqueOrderId,
		ConditionId:            condition.Id,
		ConditionCurrencyId:    conditionCurrency.Id,
		UserId:                 order.UserId,
		Currency:               conditionCurrency.Currency,
		PromotionKey:           int32(promotion.PromotionType_PromotionTypeFirstDeposit),
	}
	return reward, nil
}

func (p *MQSubHandler) isValidDepositConfig(order *mqMsg.DepositOrder, depositConfigs []int64) bool {
	return utils.SliceHas(depositConfigs, order.DepositConfigId)
}

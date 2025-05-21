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
	pUtils "git.168tzi.com/cash/promotion/utils"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"go.temporal.io/sdk/client"
	"gorm.io/gorm"
	"sort"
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

	//err = p.processLuckyWheelPromotion(ctx, order.Currency, order.UserId, order.CreateTime)
	//if err != nil {
	//	logx.WithContext(ctx).Errorf("processLuckyWheelPromotion err:%+v", err)
	//}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.DepositPromotionWorkflowTaskQueue,
			ID:        workflows.GetDepositPromotionWorkflowId(order.UserId, order.CreateTime, order.Currency),
		},
		workflows.DepositPromotionWorkflow,
		receiveData.Model,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start DepositPromotionWorkflow err(%+v)", err)
	}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx, client.StartWorkflowOptions{TaskQueue: workflows.LuckyWheelPromotionWorkflowTaskQueue, ID: workflows.GetLuckyWheelPromotionWorkflowId(order.UserId, order.CreateTime, order.Currency)}, workflows.LuckyWheelPromotionWorkflow, order.Currency, order.UserId, order.CreateTime)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionWorkflow err(%+v)", err)
		return
	}

	return nil

	userResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(context.Background(), &users.GetUserInfoByUserIdRequest{UserId: order.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if userResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", userResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", userResp.BaseResp)
	}
	// 由于充值用户也可能是代理，cashflow服务还是需要等待回调最终完成处理订单
	if userResp.User.UserType == int32(users.UserType_UserTypeAgent) {
		err = p.grantRewards(ctx, []PromotionReward{}, &order)
		logx.WithContext(ctx).Infof("DepositOrderPromotionsHandler grantRewards for agent (%d) orderId (%d), err (%+v)", order.UserId, order.Id, err)
		return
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
		logx.WithContext(ctx).Errorf("applyEligiblePromotions err(%+v)", err)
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
	return MapPromotionModeToWalletType(r.PromotionMode)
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
			pUtils.Unlock(ctx, l)
		}
	}()

	for _, promo := range promotions {
		lock, err := pUtils.AcquireLockIfNeeded(p, ctx, &promo, user.Id)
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
	logx.WithContext(ctx).Infof("applyEligiblePromotions final rewards %v，order: %v", rewards, order)
	return p.grantRewards(ctx, rewards, order)
}

func (p *MQSubHandler) grantRewards(ctx context.Context, rewards []PromotionReward, order *mqMsg.DepositOrder) error {
	transactions, userJoinRecords, req := p.resolveGrantParams(rewards, order)

	promotionTransactionDao := p.svcCtx.Dao.PromotionTransactionDao()
	joinRecordDao := p.svcCtx.Dao.UserJoinRecordDao()
	err := p.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			if len(transactions) == 0 {
				return nil
			}
			err := promotionTransactionDao.Create(ctx, transactions...)
			if err != nil {
				logx.WithContext(ctx).Errorf("CreateAdminDepositOrderLogic.CreateAdminDepositOrder Save error: %+v", err)
				return err
			}
			return nil
		},
		func() error {
			if len(userJoinRecords) == 0 {
				return nil
			}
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
			resp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, req)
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

func (p *MQSubHandler) resolveGrantParams(rewards []PromotionReward, order *mqMsg.DepositOrder) ([]*model.PromotionTransaction, []*model.UserJoinRecord, *cashFlow.GrantPromotionRequest) {
	transactions := make([]*model.PromotionTransaction, 0, len(rewards))
	userJoinRecords := make([]*model.UserJoinRecord, 0, len(rewards))
	promotionInfoList := make([]*cashFlow.PromotionInfo, 0, len(rewards))
	for _, reward := range rewards {
		if reward.UserJoinRecord != nil {
			reward.UserJoinRecord.CompleteTime = order.CreateTime
			userJoinRecords = append(userJoinRecords, reward.UserJoinRecord)
		}
		// 无效金额和不需要记录交易情况（比如只是记录活动参与）直接返回nil
		if reward.Amount.IsZero() {
			continue
		}
		txn := reward.ToPromotionTransaction()
		transactions = append(transactions, txn)
		promotionInfo := reward.ToCashFlowPromotionInfo()
		promotionInfo.TransactionId = txn.GetNewUniqueKey()
		promotionInfoList = append(promotionInfoList, promotionInfo)
	}
	req := &cashFlow.GrantPromotionRequest{
		MerchantUniqueOrderId: order.MerchantUniqueOrderId,
		Currency:              order.Currency,
		UserId:                order.UserId,
		PromotionList:         promotionInfoList,
		CompanyId:             order.CompanyId,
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

func (p *MQSubHandler) processPromotion(ctx context.Context, promo *model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (reward *PromotionReward, err error) {
	var record *model.UserJoinRecord
	// 主动参与类型活动需要判断是否已经参与
	if promo.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		// 查询活动是否参与并且未完成
		scopes := []db.Scopef{db.CompleteTimeScope(0), db.QuitTimeScope(0), db.PromotionIdScope(promo.Id), db.UserIdScope(user.Id)}
		record, err = p.svcCtx.Dao.UserJoinRecordDao().Get(ctx, user.Id, scopes...)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil
			}
			return nil, err
		}
		if record == nil {
			return nil, nil
		}
	}
	reward, err = p.evaluatePromotionReward(ctx, *promo, user, order, timezone, record)
	logx.WithContext(ctx).Infof("processPromotion evaluatePromotionReward get reward: %v， err: %v", reward, err)

	return
}

func (p *MQSubHandler) evaluatePromotionReward(ctx context.Context, promo model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string, joinRecord *model.UserJoinRecord) (reward *PromotionReward, err error) {
	switch promo.Key {
	case int32(promotion.PromotionType_PromotionTypeDeposit):
		reward, err = p.handleDepositPromotion(ctx, promo, user, order, timezone)
		logx.WithContext(ctx).Infof("evaluatePromotionReward Deposit orderId: %v， reward: %v, joinRecord: %v", order.MerchantUniqueOrderId, reward, joinRecord)
		// 充值活动没有完成状态
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 是否有每笔订单
		reward, err = p.handleFirstDepositPromotion(ctx, promo, user, order, timezone, joinRecord)
		logx.WithContext(ctx).Infof("evaluatePromotionReward Deposit orderId: %v， reward: %v, joinRecord: %v", order.MerchantUniqueOrderId, reward, joinRecord)
	}
	return
}

func (p *MQSubHandler) handleFirstDepositPromotion(ctx context.Context, promo model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string, joinRecord *model.UserJoinRecord) (reward *PromotionReward, err error) {
	firstDeposit, err := p.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(ctx, promo.Id)
	if err != nil {
		return nil, err
	}
	return p.applyFirstDepositPromotion(ctx, firstDeposit, user, order, timezone, joinRecord)
}

func (p *MQSubHandler) handleDepositPromotion(ctx context.Context, promo model.Promotion, user *users.User, order *mqMsg.DepositOrder, timezone string) (reward *PromotionReward, err error) {
	deposit, err := p.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(ctx, promo.Id)
	if err != nil {
		return nil, err
	}
	return p.applyDepositPromotion(ctx, deposit, user, order, timezone)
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

func (p *MQSubHandler) applyFirstDepositPromotion(ctx context.Context, firstDepositProm *model.FirstDepositPromotion, user *users.User, order *mqMsg.DepositOrder, timezone string, joinRecord *model.UserJoinRecord) (*PromotionReward, error) {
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

	// 判断是否完成参与的首充活动
	list, err := p.svcCtx.Dao.PromotionTransactionDao().List(ctx, model.PromotionTransaction{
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
		currency = order.DepositConfig.Currency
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
	orderResp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).GetFirstDepositOrder(ctx, &cashFlow.GetFirstDepositOrderRequest{
		UserId:   order.UserId,
		Currency: currency,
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
		logx.WithContext(ctx).Infof("this is not the first deposit order, so skip the first deposit promoition caculation, orderId: %v", order.Id)
		return nil, nil
	}

	// 找出符合当前订单情况的充值条件，优先挑选条件设置中充值金额高的
	condition, conditionCurrency := p.lookupFirstDepositPromotionCondition(ctx, order, firstDepositProm)
	if condition == nil {
		logx.WithContext(ctx).Infof("not matching first deposit promotion condition found, orderId: %v, firstDepositPromotionId: %v", order.Id, firstDepositProm.Id)
		return nil, nil
	}

	// 计算优惠金额，并且不能超过最大优惠限制
	promAmount := order.Amount.Mul(condition.PromotionPercent.Div(decimal.NewFromInt(100))).Add(conditionCurrency.PromotionStable)
	if conditionCurrency.PromotionMaxLimit.GreaterThan(decimal.Zero) && promAmount.GreaterThan(conditionCurrency.PromotionMaxLimit) {
		promAmount = conditionCurrency.PromotionMaxLimit
	}

	reward.PromotionMode = firstDepositProm.Promotion.Mode
	reward.Amount = promAmount
	reward.PromotionId = firstDepositProm.Promotion.Id
	reward.BonusRequireAmountFlow = promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier)
	reward.GameTypeList = firstDepositProm.Promotion.GameTypeList
	reward.MergeOrderAmount = firstDepositProm.Promotion.Mode == promotion.PromotionMode_PromotionModeGame
	reward.ExtraRequireAmountFlow = order.Amount.Mul(condition.CashRequireAmountFlowMultiplier)
	reward.TransactionId = order.MerchantUniqueOrderId
	reward.ConditionId = condition.Id
	reward.ConditionCurrencyId = conditionCurrency.Id
	reward.UserId = order.UserId
	reward.Currency = conditionCurrency.Currency
	reward.PromotionKey = int32(promotion.PromotionType_PromotionTypeFirstDeposit)

	return &reward, nil
}

func (p *MQSubHandler) isValidDepositConfig(order *mqMsg.DepositOrder, depositConfigs []int64) bool {
	return utils.SliceHas(depositConfigs, order.DepositConfigId)
}

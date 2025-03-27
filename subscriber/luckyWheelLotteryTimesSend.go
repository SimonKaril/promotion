package subscriber

import (
	"context"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"time"
)

const (
	maxBufferLength = 500

	meetWithdrawAmountFlow    = 1
	notMeetWithdrawAmountFlow = 0

	msgTypeFromDeposit = "msg_from_deposit"
	msgTypeFromBet     = "msg_from_bet"
)

type UserLuckyWheelEventCollector struct {
	UserId       int64
	Currency     string
	MsgType      string
	HappenedTime int64
	Event        broker.Event
	Promotion    model.LuckyWheelPromotion
}

// 全局 channel 用于接收 user_id
var eventCollector = make(chan UserLuckyWheelEventCollector, 10000)

type LuckyWheelLotteryTimesCond struct {
	UserCurrencyDepositMap           map[int64]map[string]int64
	UserCurrencyWithdrawTotalFlowMap map[int64]map[string]int64
	UserCurrencyPromotionFlowMap     map[int64]map[string]int64
	UserCurrencyWithdrawFlowMap      map[int64]map[string]int64
}

func newLuckyWheelLotteryTimesCond() *LuckyWheelLotteryTimesCond {
	return &LuckyWheelLotteryTimesCond{
		UserCurrencyDepositMap:           make(map[int64]map[string]int64),
		UserCurrencyWithdrawTotalFlowMap: make(map[int64]map[string]int64),
		UserCurrencyPromotionFlowMap:     make(map[int64]map[string]int64),
		UserCurrencyWithdrawFlowMap:      make(map[int64]map[string]int64),
	}
}

type LuckyWheelMeetData struct {
	UserId       int64                              `json:"userId"`
	Currency     string                             `json:"currency"`
	CondCurrency *model.LuckyWheelConditionCurrency `json:"condCurrency"`
}

func (p *MQSubHandler) getAvailableLuckyWheelPromotion(ctx context.Context, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	promotions, _, err := p.svcCtx.Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := p.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotions[0].Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

func (p *MQSubHandler) listAvailableLuckyWheelPromotion(ctx context.Context, happenedTime int64) ([]model.LuckyWheelPromotion, error) {
	promotions, _, err := p.svcCtx.Dao.PromotionDao().List(ctx,
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		return nil, nil
	}

	promotionIds := make([]int64, 0, len(promotions))
	for _, prom := range promotions {
		promotionIds = append(promotionIds, prom.Id)
	}

	luckyWheelPromotions, err := p.svcCtx.Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotions, nil
}

func (p *MQSubHandler) userLuckyWheelEventCollector() (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	defer func() {
		if r := recover(); r != nil {
			logx.WithContext(ctx).Errorf("Recovered from panic: %v", r)
		}
		p.UserIdCollector()
		return
	}()
	var wheelPromotions []model.LuckyWheelPromotion
	// 定时器，每 N 毫秒触发一次
	listTicker := time.NewTicker(5 * time.Minute)
	ticker := time.NewTicker(1000 * time.Millisecond)
	for {
		select {
		// 当有新的 user_id 到达时
		case collector := <-eventCollector:
			err = p.svcCtx.Cache.LuckyWheelCache().CollectUserId(ctx, collector.Promotion.PromotionId, collector.UserId, collector.Currency)
			if err != nil {
				logx.WithContext(ctx).Errorf("CollectUserId err: %v", err)
				continue
			}
			err = p.flushBuffer(ctx, &collector.Promotion, false)
			if err != nil {
				logx.WithContext(ctx).Errorf("flushBuffer err(%+v)", err)
				go func() {
					if collector.MsgType == msgTypeFromDeposit {
						p.retry(TopicDepositOrderPromotions, TopicDepositOrderPromotionsDied, collector.Event, err)
					} else if collector.MsgType == msgTypeFromBet {
						p.retry(TopicGamesBetSettlementApprovalSyncDied, TopicGamesBetSettlementApprovalSyncDied, collector.Event, err)
					}
				}()
				continue
			}
			_ = collector.Event.Ack()
		// 定时触发
		case <-ticker.C:
			ctx = trace.RecreateTraceContext(context.Background(), trace.Params{})
			for _, prom := range wheelPromotions {
				err = p.flushBuffer(ctx, &prom, true)
				if err != nil {
					logx.WithContext(ctx).Errorf("flushBuffer err(%+v)", err)
					continue
				}
			}
		case <-listTicker.C:
			wheelPromotions, err = p.listAvailableLuckyWheelPromotion(ctx, time.Now().UnixMilli())
			if err != nil {
				continue
			}
		}
	}
}

func (p *MQSubHandler) flushBuffer(ctx context.Context, prom *model.LuckyWheelPromotion, isTicker bool) (err error) {
	length, err := p.svcCtx.Cache.LuckyWheelCache().GetUserIdsLength(ctx, prom.PromotionId)
	if err != nil {
		return err
	}
	// 如果缓冲区达到一定大小或者到了定时，立即触发查询
	if (length >= maxBufferLength || isTicker) && length > 0 {
		//延迟10s执行这一批用户的数据
		userIdToCurrencyMap, err := p.svcCtx.Cache.LuckyWheelCache().GetUserIds(ctx, prom.PromotionId)
		if err != nil {
			logx.WithContext(ctx).Errorf("LuckyWheelCache.GetUserIds:%d error(%v)", prom.PromotionId, err)
			return err
		}

		go func() {
			ticker := time.After(10 * time.Second)
			<-ticker
			err := p.grantLuckyWheelLotteryTimes(prom, userIdToCurrencyMap)
			if err != nil {
				logx.WithContext(ctx).Errorf("grantLuckyWheelLotteryTimes error(%v)", err)
				err := p.svcCtx.Cache.LuckyWheelCache().CollectUserIds(ctx, prom.PromotionId, userIdToCurrencyMap)
				if err != nil {
					logx.WithContext(ctx).Errorf("LuckyWheelCache.CollectUserIds error(%v)", err)
				}
			}
		}()
	}

	return nil
}

func (p *MQSubHandler) grantLuckyWheelLotteryTimes(prom *model.LuckyWheelPromotion, userIdToCurrencyMap map[int64]string) error {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	redisLock, err := utils.AcquireLockForGrantLuckyLotteryTimes(p, ctx, prom.PromotionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("try to get promotion:%d, AcquireLockForGrantLuckyLotteryTimes error(%v)", prom.PromotionId, err)
		return err
	}
	defer utils.Unlock(ctx, redisLock)
	luckWheelCond, err := p.getUsersLuckyWheelCondition(ctx, userIdToCurrencyMap, prom)
	if err != nil {
		logx.WithContext(ctx).Errorf("try to get promotion:%d, getUsersTotalBetAndDeposit error(%v)", prom.PromotionId, err)
		_ = p.svcCtx.Cache.LuckyWheelCache().CollectUserIds(ctx, prom.PromotionId, userIdToCurrencyMap)
		return err
	}

	userIds := make([]int64, 0, len(userIdToCurrencyMap))
	for uId, _ := range userIdToCurrencyMap {
		userIds = append(userIds, uId)
	}

	condCurrency := getLuckyWheelLotteryTimesAward(prom)
	//循环检查每个用户是否满足要求并发放抽奖次数
	err = p.batchUpdateUserSpinTimesRecord(ctx, prom.PromotionId, condCurrency, userIdToCurrencyMap, luckWheelCond)
	if err != nil {
		return err
	}

	return nil
}

func (p *MQSubHandler) getUsersLuckyWheelCondition(ctx context.Context, userIdToCurrencyMap map[int64]string, prom *model.LuckyWheelPromotion) (*LuckyWheelLotteryTimesCond, error) {

	luckyWheelCond := newLuckyWheelLotteryTimesCond()
	userIds := make([]int64, 0, len(userIdToCurrencyMap))
	for uId, _ := range userIdToCurrencyMap {
		userIds = append(userIds, uId)
	}
	//检查用户是否能参与该活动
	if prom.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		// 检查是否参与此活动并且非退出非完成
		records, err := p.svcCtx.Dao.UserJoinRecordDao().ListByUserIds(ctx, userIds, db.PromotionIdScope(prom.PromotionId), db.Quit(0), db.Completed(0), db.PromotionFilterScope(
			db.EventTimeScope(time.Now().UnixMilli()),
			db.DisabledScope(false),
		))
		if err != nil {
			logx.WithContext(ctx).Errorf("UserJoinRecordDao.Get err: %v", err)
			return nil, err
		}

		userIds = userIds[:0]
		for _, record := range records {
			userIds = append(userIds, record.UserId)
		}
	}

	err := mr.Finish(
		func() error {
			//获取充值的总额
			cashFlowClient := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn())
			req := &cashFlow.GetUsersDepositAmountRequest{
				Ids:       make([]int64, 0),
				StartTime: prom.Promotion.EventStart,
				EndTime:   time.Now().UnixMilli(),
			}
			req.Ids = userIds
			depositAmountResp, err := cashFlowClient.GetUsersDepositAmount(ctx, req)
			if err != nil || depositAmountResp.BaseResp.Code != svcErr.Success {
				logx.WithContext(ctx).Errorf("GetUsersDepositAmount:%d msg: %s error(%v)", depositAmountResp.BaseResp.Code, depositAmountResp.BaseResp.Message, err)
				return err
			}

			for uId, deposit := range depositAmountResp.Data {
				currency, ok := userIdToCurrencyMap[uId]
				if !ok {
					continue
				}
				amount, ok := deposit.Amount[currency]
				if !ok {
					continue
				}
				amountDecimal, _ := decimal.NewFromString(amount)
				luckyWheelCond.UserCurrencyDepositMap[uId] = map[string]int64{currency: amountDecimal.IntPart()}
			}

			return nil
		},
		func() error {
			//获取用户钱包提款的流水要求
			financeClient := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn())
			wallets, err := financeClient.BatchListUserWallet(ctx, &finance.BatchListUserWalletRequest{
				UserIdList: userIds,
			})
			if err != nil {
				return err
			}
			for _, wallet := range wallets.WalletList {
				totalRequireAmountFlowDecimal, _ := decimal.NewFromString(wallet.TotalRequireAmountFlow)
				totalAmountFlowDecimal, _ := decimal.NewFromString(wallet.TotalAmountFlow)
				if totalRequireAmountFlowDecimal.GreaterThan(totalAmountFlowDecimal) {
					luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId] = map[string]int64{wallet.Currency: notMeetWithdrawAmountFlow}
				} else {
					luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId] = map[string]int64{wallet.Currency: meetWithdrawAmountFlow}
				}
			}

			return nil
		},
		func() error {
			//获取用户当前达到的流水
			userAmountFlows, err := p.svcCtx.Dao.UserAmountFlowDao().ListByUserIds(ctx, userIds, prom.PromotionId)
			if err != nil {
				return err
			}
			for _, userAmountFlow := range userAmountFlows {
				luckyWheelCond.UserCurrencyPromotionFlowMap[userAmountFlow.UserId] = map[string]int64{userAmountFlow.Currency: userAmountFlow.PromotionAmountFlow.IntPart()}
				luckyWheelCond.UserCurrencyWithdrawFlowMap[userAmountFlow.UserId] = map[string]int64{userAmountFlow.Currency: userAmountFlow.WithdrawAmountFlow.IntPart()}
			}

			return nil
		},
	)

	if err != nil {
		return luckyWheelCond, err
	}

	return luckyWheelCond, nil
}

func getLuckyWheelLotteryTimesAward(prom *model.LuckyWheelPromotion) map[string][]*model.LuckyWheelConditionCurrency {
	result := make(map[string][]*model.LuckyWheelConditionCurrency)
	for _, cond := range prom.LuckyWheelConditionList {
		for _, condCurrency := range cond.CurrencyAmountInfo {
			condCurrency := condCurrency
			if _, ok := result[condCurrency.Currency]; !ok {
				result[condCurrency.Currency] = make([]*model.LuckyWheelConditionCurrency, 0, len(cond.CurrencyAmountInfo))
			}

			result[condCurrency.Currency] = append(result[condCurrency.Currency], &condCurrency)
		}
	}

	return result
}

func (p *MQSubHandler) isLuckyWheelCondMeet(ctx context.Context, uId int64, cur string, promotionId int64, luckWheelCond *LuckyWheelLotteryTimesCond, condCurrency *model.LuckyWheelConditionCurrency) (pass bool) {
	pass = false
	//检查 累计充值要求
	currencyToDepositAmount, ok := luckWheelCond.UserCurrencyDepositMap[uId]
	if !ok {
		return
	}
	depositAmount, ok := currencyToDepositAmount[cur]
	if !ok {
		return
	}
	if condCurrency.TotalAmountRequire.IntPart() > depositAmount {
		return
	}
	//检查 提款流水要求
	currencyToWithdrawTotalFlowAmount, ok := luckWheelCond.UserCurrencyWithdrawTotalFlowMap[uId]
	if !ok {
		return
	}
	meet, ok := currencyToWithdrawTotalFlowAmount[cur]
	if !ok {
		return
	}
	if meet == notMeetWithdrawAmountFlow {
		return
	}
	// 检查 流水要求
	currencyToWithdrawInitialFlowAmount, ok := luckWheelCond.UserCurrencyWithdrawFlowMap[uId]
	if !ok {
		return
	}
	currencyToPromotionFlowAmount, ok := luckWheelCond.UserCurrencyPromotionFlowMap[uId]
	if !ok {
		return
	}
	withdrawInitialAmount, ok := currencyToWithdrawInitialFlowAmount[cur]
	if !ok {
		return
	}
	promotionFlowAmount, ok := currencyToPromotionFlowAmount[cur]
	if !ok {
		return
	}

	if promotionFlowAmount+withdrawInitialAmount < condCurrency.TotalFlowAmountRequire.IntPart() {
		return
	}

	//还要检查是否detailRecord已经发放过该奖励了，如果发放过就不在发放
	//查詢的次數太多，考虑加入到redis中
	exist, err := p.svcCtx.Cache.LuckyWheelCache().ExistLotteryTimesGiftUniqueKey(ctx, promotionId, uId, condCurrency.ConditionId, condCurrency.Id)
	if err == nil {
		return exist
	}

	exist, err = p.svcCtx.Dao.UserSpinTimesRecordDetailDao().Exist(ctx, &model.UserSpinTimesRecordDetail{
		UserId:              uId,
		PromotionId:         promotionId,
		ConditionId:         condCurrency.ConditionId,
		ConditionCurrencyId: condCurrency.Id,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.Exist failed:%v", err)
		return
	}

	err = p.svcCtx.Cache.LuckyWheelCache().SetLotteryTimesGiftUniqueKey(ctx, promotionId, uId, condCurrency.ConditionId, condCurrency.Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelCache.SetLotteryTimesGiftUniqueKey failed:%v", err)
	}

	return exist
}

func (p *MQSubHandler) batchUpdateUserSpinTimesRecord(ctx context.Context, promotionId int64, condCurrency map[string][]*model.LuckyWheelConditionCurrency, userIdToCurrencyMap map[int64]string, luckWheelCond *LuckyWheelLotteryTimesCond) error {
	// 找到已满足优惠条件的用户
	meetUserCurrencyCondition := make(map[int64]map[string]*model.LuckyWheelConditionCurrency, 0)
	for uId, cur := range userIdToCurrencyMap {
		condCurrencies, ok := condCurrency[cur]
		if !ok {
			continue
		}
		for _, c := range condCurrencies {
			c := c
			if !p.isLuckyWheelCondMeet(ctx, uId, cur, promotionId, luckWheelCond, c) {
				continue
			}
			if _, ok := meetUserCurrencyCondition[uId]; !ok {
				meetUserCurrencyCondition[uId] = make(map[string]*model.LuckyWheelConditionCurrency)
			}
			meetUserCurrencyCondition[uId][cur] = c
		}
	}
	meetUserIds := make([]int64, 0)
	for k, _ := range meetUserCurrencyCondition {
		meetUserIds = append(meetUserIds, k)
	}
	start, end := instrument.GetStartAndEndOfTodayByTimezone("")
	//检查是否今日已有 user_spin_times_record, 没有则创建, 有就更新
	userSpinTimesRecords, err := p.svcCtx.Dao.UserSpinTimesRecordDao().ListByUserIds(ctx, meetUserIds, promotionId, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		logx.WithContext(ctx).Errorf("userSpinTimesRecords.ListByUserIds userIds:%v promotionId:%d, start:%d, end:%d, err:%v", meetUserIds, promotionId, start, end, err)
		return err
	}
	//存储的是已经存在的record
	userCurrencyToRecord := make(map[int64]map[string]*model.UserSpinTimesRecord)
	for _, r := range userSpinTimesRecords {
		r := r
		if _, ok := userCurrencyToRecord[r.UserId]; !ok {
			userCurrencyToRecord[r.UserId] = make(map[string]*model.UserSpinTimesRecord)
		}
		userCurrencyToRecord[r.UserId][r.Currency] = r
	}
	createRecords := make([]*model.UserSpinTimesRecord, 0)
	updateRecords := make([]*model.UserSpinTimesRecord, 0)
	notExistUserIds := make([]int64, 0)
	for uId, curToCond := range meetUserCurrencyCondition {
		for cur, cond := range curToCond {
			m := model.UserSpinTimesRecord{
				UserId:          uId,
				PromotionId:     promotionId,
				Currency:        cur,
				SystemGiftTimes: int32(cond.PromotionStable.IntPart()),
				ResidueTimes:    int32(cond.PromotionStable.IntPart()),
			}
			//如果不存在就需要创建
			currencyToRecord, ok := userCurrencyToRecord[uId]
			if !ok {
				createRecords = append(createRecords, &m)
				notExistUserIds = append(notExistUserIds, uId)
				continue
			}
			r, ok := currencyToRecord[cur]
			if !ok {
				createRecords = append(createRecords, &m)
				notExistUserIds = append(notExistUserIds, uId)
				continue
			}
			//如果存在就更新
			r.SystemGiftTimes += int32(cond.PromotionStable.IntPart())
			r.ResidueTimes += int32(cond.PromotionStable.IntPart())
			updateRecords = append(updateRecords, r)
		}
	}
	// 新增不存在的，但要先统计所有不存在的uid - promotion, 如果存在最近的记录需要把 剩余的次数 加到今天 在create， 如果不存在则直接create
	nearestRecord, err := p.svcCtx.Dao.UserSpinTimesRecordDao().GetNearestRecordByUserIds(ctx, notExistUserIds, promotionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.GetNearestRecordByUserIds userIds: %v, promotionId: %v error:%v", notExistUserIds, promotionId, err)
		return err
	}
	nearestUserCurrencyToRecord := make(map[int64]map[string]*model.UserSpinTimesRecord)
	for _, r := range nearestRecord {
		r := r
		if _, ok := nearestUserCurrencyToRecord[r.UserId]; !ok {
			nearestUserCurrencyToRecord[r.UserId] = make(map[string]*model.UserSpinTimesRecord)
		}
		nearestUserCurrencyToRecord[r.UserId][r.Currency] = r
	}
	for _, r := range createRecords {
		r := r
		currencyToRecord, ok := nearestUserCurrencyToRecord[r.UserId]
		if !ok {
			continue
		}
		record, ok := currencyToRecord[r.Currency]
		if !ok {
			continue
		}
		r.ResidueTimes += record.ResidueTimes
		r.LastDayResidueTimes = record.ResidueTimes
	}
	createRecordDetails := make([]*model.UserSpinTimesRecordDetail, 0, len(meetUserCurrencyCondition))
	for uid, currencyToCond := range meetUserCurrencyCondition {
		for cur, cond := range currencyToCond {
			m := model.UserSpinTimesRecordDetail{
				UserId:              uid,
				PromotionId:         promotionId,
				Currency:            cur,
				ConditionId:         cond.ConditionId,
				ConditionCurrencyId: cond.Id,
				Times:               int32(cond.PromotionStable.IntPart()),
				OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem),
			}
			createRecordDetails = append(createRecordDetails, &m)
		}
	}

	//更新數據庫
	recordDao := p.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := p.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err = p.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err = recordDao.Save(ctx, updateRecords...)
			if err != nil {
				logx.WithContext(ctx).Errorf("recordDao.Save(updateRecords...) error:%v", err)
				return err
			}
			return nil
		},
		func() error {
			err = recordDao.Create(ctx, createRecords...)
			if err != nil {
				logx.WithContext(ctx).Errorf("recordDao.Create(createRecords...) error:%v", err)
				return err
			}
			return nil
		},
		func() error {
			err = detailRecordDao.Create(ctx, createRecordDetails...)
			if err != nil {
				logx.WithContext(ctx).Errorf("detailRecordDao.Create(createRecordDetails...) error:%v", err)
				return err
			}
			return nil
		},
	})
	if err != nil {
		return err
	}

	return nil
}

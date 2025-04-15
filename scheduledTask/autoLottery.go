package scheduledTask

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"sync"
	"time"
)

const (
	pageSizeLimit        = 100000
	concurrentWorkerSize = 100
	maxRetryTimes        = 3
	maxExecuteTime       = 30 * time.Minute
)

type luckyWheelPromotion struct {
	svcCtx *svc.ServiceContext
}

type LotteryResult struct {
	recordId int64
	success  bool
}

func (l *luckyWheelPromotion) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	logx.WithContext(ctx).Infof("luckyWheelPromotion run at %v", time.Now().String())
	proms := l.listLatestLuckyWheelPromotion(ctx)
	companyIds := make([]int64, 0, len(proms))
	for _, p := range proms {
		companyIds = append(companyIds, p.Promotion.CompanyId)
	}
	userResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListUserWithExtra(ctx, &users.ListUserWithExtraRequest{UserId: companyIds})
	if err != nil || userResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId err: %v", err)
		return
	}
	companyTimezone := make(map[int64]string)
	for _, user := range userResp.UserList {
		if user.User == nil || user.CompanyExtra == nil {
			logx.WithContext(ctx).Errorf("user.User nil: %+v", user)
			continue
		}
		companyTimezone[user.User.CompanyId] = user.CompanyExtra.Timezone
	}

	for _, p := range proms {
		if p.Promotion.EventEnd >= time.Now().UnixMilli() {
			continue
		}
		if !p.Promotion.AutoLottery {
			continue
		}

		l.execute(ctx, &p, companyTimezone[p.Promotion.CompanyId])
	}
}

func (l *luckyWheelPromotion) listLatestLuckyWheelPromotion(ctx context.Context) []model.LuckyWheelPromotion {
	promotions, err := l.svcCtx.Dao.PromotionDao().GroupByCompanyId(ctx,
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil
	}

	promotionIds := make([]int64, 0, len(promotions))
	for _, prom := range promotions {
		promotionIds = append(promotionIds, prom.Id)
	}

	luckyWheelPromotions, err := l.svcCtx.Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil
	}

	return luckyWheelPromotions
}

func (l *luckyWheelPromotion) execute(ctx context.Context, prom *model.LuckyWheelPromotion, timezone string) {
	logx.WithContext(ctx).Infof("lucky wheel auto lottery execute: %+v", *prom)
	//获取奖品列表
	prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByModel(ctx, &model.LuckyWheelPrize{PromotionReferId: prom.Id})
	if err != nil {
		logx.WithContext(ctx).Errorf("get lucky wheel prize failed, err: %v", err)
		return
	}
	if len(prizes) == 0 {
		logx.WithContext(ctx).Infof("no prize record, promotionId: %d", prom.PromotionId)
		return
	}
	currencyToPrizes := make(map[string][]*model.LuckyWheelPrize)
	for _, prize := range prizes {
		currencyToPrizes[prize.Currency] = append(currencyToPrizes[prize.Currency], prize)
	}

	recordChan := make(chan *model.UserSpinTimesRecord, pageSizeLimit)
	count, err := l.preHandleUserSpinTimesRecords(ctx, prom.PromotionId, recordChan, currencyToPrizes, timezone)
	if err != nil || count <= 0 {
		logx.WithContext(ctx).Errorf("preHandleUserSpinTimesRecords err: %v, count: %d", err, count)
		return
	}
	time.Sleep(3 * time.Second)
	var sendCount int64
	userIdToLotteryTimes := make(map[int64]int32)
	retryChan := make(chan *model.UserSpinTimesRecord, pageSizeLimit)
	generateFunc := func(source chan<- *model.UserSpinTimesRecord) {
		for record := range recordChan {
			sendCount++
			userIdToLotteryTimes[record.UserId] = record.ResidueTimes
			source <- record
		}
		for record := range retryChan {
			source <- record
		}
	}

	var retryTimes sync.Map
	var finishedCount int64
	var lock sync.Mutex
	safeClose := sync.OnceFunc(func() {
		close(retryChan)
	})
	//给每个用户抽奖
	mapperFunc := func(record *model.UserSpinTimesRecord, writer mr.Writer[LotteryResult], cancel func(error)) {
		finishRecordFunc := func(record *model.UserSpinTimesRecord, success bool) {
			lock.Lock()
			defer lock.Unlock()
			writer.Write(LotteryResult{record.Id, success})
			finishedCount++
			logx.WithContext(ctx).Debugf("finished count: %d", finishedCount)
			if finishedCount >= sendCount {
				safeClose()
			}
			go l.recordLog(ctx, record, prom.Promotion.CompanyId, userIdToLotteryTimes[record.UserId], record.ResidueTimes, promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery)
		}
		//每个用户抽奖失败了重试 maxRetryTimes 次
		if v, ok := retryTimes.Load(record.Id); !ok {
			retryTimes.Store(record.Id, 0)
		} else {
			v := v.(int)
			retryTimes.Store(record.Id, v+1)
			if v+1 >= maxRetryTimes {
				finishRecordFunc(record, false)
				return
			}
		}

		//给每个用户加锁避免并发问题, 在减少次数发奖励之后在释放锁
		concurrentLock := l.svcCtx.RDLSource.DrawLuckyWheelDL(record.UserId, record.PromotionId)
		releaseLockFunc := func() {
			release, err := concurrentLock.ReleaseCtx(context.WithoutCancel(ctx))
			if err != nil {
				logx.WithContext(ctx).Errorf("lock.ReleaseCtx err: %v release: %d", err, release)
			}
			retryChan <- record
		}
		awarded, err := concurrentLock.AcquireCtx(ctx)
		if err != nil || !awarded {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %v", err, awarded)
			releaseLockFunc()
			return
		}
		tempPrizes := currencyToPrizes[record.Currency]
		prize := instrument.Spin(&tempPrizes)
		if prize == nil {
			logx.WithContext(ctx).Errorf("AutoLottery all prize is over award limit, promotionId: %d", prom.PromotionId)
			residueTimes := record.ResidueTimes
			record.ResidueTimes = 0
			err = l.svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, record)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.Save err: %v", err)
			} else {
				retryTimes.Store(record.Id, maxRetryTimes)
				go l.recordLog(ctx, record, prom.Promotion.CompanyId, userIdToLotteryTimes[record.UserId], residueTimes, promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset)
			}
			releaseLockFunc()
			return
		}
		logx.WithContext(ctx).Infof("AutoLottery prize: %+v, record: %+v", prize, record)
		limited, err := l.CheckUserTriggerAwardLimited(ctx, record.UserId, record.Currency, timezone, prom)
		if err != nil {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %d", err, awarded)
			releaseLockFunc()
			return
		}
		if limited != promEnum.LimitedAwardUnknown {
			logx.WithContext(ctx).Errorf("AutoLottery user: +%v trigger award limited: %d", *record, limited)
			residueTimes := record.ResidueTimes
			record.ResidueTimes = 0
			err := l.svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, record)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.Save err: %v", err)
			} else {
				retryTimes.Store(record.Id, maxRetryTimes)
				go l.recordLog(ctx, record, prom.Promotion.CompanyId, userIdToLotteryTimes[record.UserId], residueTimes, promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset)
			}
			releaseLockFunc()
			return
		}

		var conditionId int64
		for _, con := range prom.LuckyWheelConditionList {
			if d := con.Extra.Data(); d.Currency == record.Currency {
				conditionId = con.Id
				break
			}
		}

		// 事务操作, 确认奖励是否足够，记录用户抽奖记录, 记录奖励金
		transactionId := instrument.GetLuckWheelTransactionId(record.UserId, record.PromotionId, prize.Id)
		awarded, err = l.svcCtx.Dao.LuckWheelPrizeDao().AwardPrizeForAutoLottery(ctx, prize.Id, conditionId, prom.Promotion.CompanyId, transactionId, record, prize)
		if err != nil {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %d", err, awarded)
			releaseLockFunc()
			return
		}

		// 如果剩余奖励不足或者奖励奖励金为0则表示未中奖，不发放奖励金
		if !awarded {
			logx.Debugf("AutoLottery result user: +%v awarded: %v", *record, awarded)
			if record.ResidueTimes == 0 { //如果已经没次数了，直接停止处理
				retryTimes.Store(record.Id, maxRetryTimes)
			} else { //更新prize的数据表示该prize已经没法中奖了，让该用户重新去抽奖
				v, _ := retryTimes.Load(record.Id)
				retryTimes.Store(record.Id, v.(int)-1)
			}
			releaseLockFunc()

			return
		}

		//通过kafka通知发放奖励金
		msg := subscriber.PromotionDisbursementSync{
			TransactionId: transactionId,
		}
		data, _ := json.Marshal(msg)
		err = l.svcCtx.Kafka.Publish(subscriber.TopicLuckyWheelDisbursement, &broker.Message{
			Body: data,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("publish mq publish err(%+v)", err)
			releaseLockFunc()
			return
		}

		if record.ResidueTimes > 0 {
			v, _ := retryTimes.Load(record.Id)
			retryTimes.Store(record.Id, v.(int)-1)
			releaseLockFunc()
			return
		}

		finishRecordFunc(record, true)
	}

	reducerFunc := func(pipe <-chan LotteryResult, writer mr.Writer[[]int64], cancel func(error)) {
		failedIds := make([]int64, 0, len(pipe))
		for r := range pipe {
			if !r.success {
				failedIds = append(failedIds, r.recordId)
			}
		}
		writer.Write(failedIds)
	}

	go func() {
		ticker := time.After(maxExecuteTime)
		select {
		case <-ticker:
			safeClose()
		}
	}()

	ids, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(concurrentWorkerSize))
	logx.WithContext(ctx).Infof("record: %v failed to auto lottery", ids)
}

func (l *luckyWheelPromotion) preHandleUserSpinTimesRecords(ctx context.Context, promotionId int64, recordChan chan<- *model.UserSpinTimesRecord, currencyToPrizes map[string][]*model.LuckyWheelPrize, timezone string) (int64, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	nowTimestamp := time.Now().In(loc).UnixMilli()
	yesterday := time.Now().In(loc).AddDate(0, 0, -1)
	lastDayTimestamp := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, loc).UnixMilli()
	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(ctx, nil, db.CreateTimeBetweenScope(lastDayTimestamp, nowTimestamp), db.Where("residue_times > ?", 0))
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.CountByModel err: %v", err)
		return 0, err
	}
	if count <= 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecordDao.CountByModel count: %v, auto lottery finished", count)
		return count, nil
	}

	go func() {
		// 这里目的要先判断是否已经没有奖了，没有奖了就把所有用户剩余次数清空
		currencyToNoPrize := make(map[string]bool)
		for _, prizes := range currencyToPrizes {
			currencyToNoPrize[prizes[0].Currency] = instrument.IsPrizeAllLimited(prizes)
		}
		var i int64
		for i = 0; i < count; i += pageSizeLimit {
			size := count - i
			if size > pageSizeLimit {
				size = pageSizeLimit
			}
			userSpinTimesRecords, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListUserIds(ctx, promotionId, int(size), int(i*pageSizeLimit), loc)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.PageListUserIds err: %v", err)
				return
			}

			updateRecords := make([]*model.UserSpinTimesRecord, 0, len(userSpinTimesRecords))
			for _, userSpinTimesRecord := range userSpinTimesRecords {
				u := userSpinTimesRecord
				if currencyToNoPrize[u.Currency] {
					u.ResidueTimes = 0
					updateRecords = append(updateRecords, u)
					continue
				}

				recordChan <- u
			}

			if len(updateRecords) == 0 {
				continue
			}

			err = l.svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, updateRecords...)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.Save err: %v", err)
				continue
			}
		}
		close(recordChan)
	}()

	return count, nil
}

func (l *luckyWheelPromotion) CheckUserTriggerAwardLimited(ctx context.Context, userId int64, currency, timezone string, prom *model.LuckyWheelPromotion) (limited int, err error) {
	data := model.LuckyWheelConditionExtra{}
	for _, con := range prom.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == currency {
			data = d
			break
		}
	}
	//检查是否开启限制中奖
	if !data.LimitedAward {
		return
	}

	var permitted bool
	if data.DailyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 1, nil)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.DailyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardDaily
			return
		}
	}

	if data.WeeklyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 7, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.WeeklyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardWeekly
			return
		}
	}

	if data.MonthlyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 30, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.MonthlyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardMonthly
			return
		}
	}

	return
}

func (l *luckyWheelPromotion) isDrawPermittedByLimitAward(ctx context.Context, userId, promotionId int64, currency string, start, end int64, limit int32) (bool, error) {
	where := model.UserSpinTimesRecordDetail{
		UserId:        userId,
		PromotionId:   promotionId,
		Currency:      currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
	}
	spinsTimes, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().Count(ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		logx.WithContext(ctx).Errorf("get user spins today failed, err: %v", err)
		return false, err
	}

	if int32(spinsTimes) < limit {
		return false, nil
	}

	return true, nil
}

func (l *luckyWheelPromotion) recordLog(ctx context.Context, record *model.UserSpinTimesRecord, companyId int64, oriTimes, residueTimes int32, operationType promotion.LuckyWheelLotteryTimesOperation) error {
	//记录日志, todo: 414版本暂不记录
	//_ = instrument.RecordOperationLog(ctx, l.svcCtx, instrument.RecordLogContext{
	//	Origin:        map[string]interface{}{},
	//	Updated:       map[string]interface{}{},
	//	Action:        opsLog.ActionType_UPDATE,
	//	FirstModule:   opsLog.FirstModule_PROMOTION,
	//	SecondModule:  "会员",
	//	ActionContent: "系统自动抽奖",
	//	RpcApi:        "promotion.AutoLottery",
	//	TargetUserId:  companyId,
	//})

	details := make([]*model.UserSpinTimesRecordDetail, 0)
	if operationType == promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery {
		details = append(details, &model.UserSpinTimesRecordDetail{
			UserId:        record.UserId,
			PromotionId:   record.PromotionId,
			Currency:      record.Currency,
			OperationType: int32(operationType),
			Times:         oriTimes,
		})
	} else if operationType == promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset {
		details = append(details, &model.UserSpinTimesRecordDetail{
			UserId:        record.UserId,
			PromotionId:   record.PromotionId,
			Currency:      record.Currency,
			OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery),
			Times:         oriTimes - residueTimes,
		})
		if residueTimes != 0 {
			details = append(details, &model.UserSpinTimesRecordDetail{
				UserId:        record.UserId,
				PromotionId:   record.PromotionId,
				Currency:      record.Currency,
				OperationType: int32(operationType),
				Times:         residueTimes,
			})
		}
	}
	//记录 操作详情
	err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().Save(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery save user spin_times_detail failed, err: %v", err)
		return err
	}

	return nil
}

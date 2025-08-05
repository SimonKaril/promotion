package scheduledTask

import (
	"context"
	"encoding/json"
	"fmt"
	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pageSizeLimit        = 100000
	concurrentWorkerSize = 100
	maxRetryTimes        = 3
	maxExecuteTime       = 30 * time.Minute
	promRetryMaxIdleTime = 3600000 * 3
)

type luckyWheelPromotion struct {
	svcCtx *svc.ServiceContext
}

type LotteryResult struct {
	recordId int64
	success  bool
	userId   int64
}

type SpinResult struct {
	result []LotteryResult
}

func (l *luckyWheelPromotion) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	logx.WithContext(ctx).Infof("luckyWheelPromotion run at %v", time.Now().String())
	proms := l.listLatestLuckyWheelPromotion(ctx)
	companyIds := make([]int64, 0, len(proms))
	for _, p := range proms {
		companyIds = append(companyIds, p.Promotion.CompanyId)
	}
	companyIds = utils.UniqueSlice(companyIds)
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
	companyIdToLatestPromId := l.listLatestCompanyPromotionId(ctx, &companyIds)
	logx.WithContext(ctx).Infof("luckyWheelPromotion run companyIdToLatestPromId: %v", companyIdToLatestPromId)
	for _, p := range proms {
		// 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间
		if (p.Extra.Data().DrawEndTime > 0 && p.Extra.Data().DrawEndTime >= time.Now().UnixMilli()) ||
			p.Promotion.EventEnd >= time.Now().UnixMilli() {
			continue
		}

		if !p.Promotion.AutoLottery {
			continue
		}

		if id, ok := companyIdToLatestPromId[p.Promotion.CompanyId]; ok && p.PromotionId < id {
			continue
		}

		l.execute(ctx, &p, companyTimezone[p.Promotion.CompanyId])
	}
}

func getCompanyLatestPromIdKey(companyId int64) string {
	return fmt.Sprintf("luckywheel:CompanyProm:%d", companyId)
}

func (l *luckyWheelPromotion) listLatestCompanyPromotionId(ctx context.Context, companyIds *[]int64) map[int64]int64 {
	keys := make([]string, 0, len(*companyIds))
	for _, id := range *companyIds {
		keys = append(keys, getCompanyLatestPromIdKey(id))
	}
	data, err := l.svcCtx.Dao.UserMetaDataDao().ListByKeys(ctx, keys)
	if err != nil {
		logx.WithContext(ctx).Errorf("userMetaDataDao.ListByKeys err: %v", err)
		return nil
	}

	m := make(map[int64]int64)
	for _, d := range data {
		promId, _ := strconv.ParseInt(d.Value, 10, 64)
		splits := strings.Split(d.Key, ":")
		companyIdStr := splits[len(splits)-1]
		companyId, _ := strconv.ParseInt(companyIdStr, 10, 64)
		m[companyId] = promId
	}

	return m
}

func (l *luckyWheelPromotion) listLatestLuckyWheelPromotion(ctx context.Context) []model.LuckyWheelPromotion {
	//先找到最近三小时内结束的所有转盘活动，因为1小时执行一次的原因有3次容错机会
	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(ctx,
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.EventEndNearThreeHour(time.Now().UnixMilli()),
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
	//服务锁，锁住promotionId，只让其中一个服务去执行自动抽奖
	serverLock := l.svcCtx.RDLSource.AutoLotteryWheelDL(prom.PromotionId)
	defer serverLock.ReleaseCtx(context.WithoutCancel(ctx))

	locked, err := serverLock.AcquireCtx(ctx)
	if err != nil || !locked {
		logx.WithContext(ctx).Errorf("lucky wheel auto lottery execute err: %+v, other server is running: %v", err, locked)
		return
	}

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
	count, err := l.preHandleUserSpinTimesRecords(ctx, prom.PromotionId, recordChan, currencyToPrizes)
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
		if sendCount == 0 {
			return
		}
		for record := range retryChan {
			source <- record
		}
	}

	var retryTimesMap sync.Map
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
			writer.Write(LotteryResult{record.Id, success, record.UserId})
			finishedCount++
			logx.WithContext(ctx).Debugf("finished count: %d", finishedCount)
			if finishedCount >= sendCount {
				safeClose()
			}
			go l.recordLog(ctx, record, prom.Promotion.CompanyId, userIdToLotteryTimes[record.UserId])
		}
		//每个用户抽奖失败了重试 maxRetryTimes 次
		if _, ok := retryTimesMap.Load(record.Id); !ok {
			retryTimesMap.Store(record.Id, 0)
		}

		//给每个用户加锁避免并发问题, 在减少次数发奖励之后在释放锁
		concurrentLock := l.svcCtx.RDLSource.DrawLuckyWheelDL(record.UserId, record.PromotionId)
		releaseLockFunc := func() {
			release, err := concurrentLock.ReleaseCtx(context.WithoutCancel(ctx))
			if err != nil {
				logx.WithContext(ctx).Errorf("lock.ReleaseCtx err: %v release: %d", err, release)
			}
			if record.ResidueTimes == 0 {
				finishRecordFunc(record, true)
				return
			}
			v, _ := retryTimesMap.Load(record.Id)
			retryTimes := v.(int)
			retryTimesMap.Store(record.Id, retryTimes+1)
			if retryTimes+1 >= maxRetryTimes { //todo: ? 如何区分次数超时了、触发限制和没有奖项了，暂时不区分
				finishRecordFunc(record, false)
				return
			}

			retryChan <- record
		}
		defer releaseLockFunc()
		awarded, err := concurrentLock.AcquireCtx(ctx)
		if err != nil || !awarded {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %v", err, awarded)
			return
		}
		tempPrizes := currencyToPrizes[record.Currency]
		prize := instrument.Spin(&tempPrizes)
		if prize == nil {
			logx.WithContext(ctx).Errorf("AutoLottery all prize is over award limit, promotionId: %d", prom.PromotionId)
			retryTimesMap.Store(record.Id, maxRetryTimes)
			return
		}
		logx.WithContext(ctx).Infof("AutoLottery prize: %+v, record: %+v", prize, record)
		limited, err := l.CheckUserTriggerAwardLimited(ctx, record.UserId, record.Currency, timezone, prom)
		if err != nil {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %d", err, awarded)
			return
		}
		if limited != promEnum.LimitedAwardUnknown {
			logx.WithContext(ctx).Errorf("AutoLottery user: +%v trigger award limited: %d", *record, limited)
			retryTimesMap.Store(record.Id, maxRetryTimes)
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
			return
		}

		// 如果剩余奖励不足或者奖励奖励金为0则表示未中奖，不发放奖励金
		if !awarded {
			logx.Debugf("AutoLottery result user: +%v awarded: %v", *record, awarded)
			if record.ResidueTimes != 0 { //更新了prize的数据表示该prize已经没法中奖了，让该用户重新去抽奖
				v, _ := retryTimesMap.Load(record.Id)
				retryTimesMap.Store(record.Id, v.(int)-1)
			} //如果已经没次数了，在defer中作为正常结束处理
			return
		}

		//通过kafka通知发放奖励金
		msg := mq.PromotionDisbursementSync{
			TransactionId: transactionId,
		}
		data, _ := json.Marshal(msg)
		err = l.svcCtx.Kafka.Publish(mq.TopicLuckyWheelDisbursement, &broker.Message{
			Body: data,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("AutoLottery publish mq publish err(%+v)", err)
			return
		}

		if record.ResidueTimes > 0 { //再次去抽奖
			v, _ := retryTimesMap.Load(record.Id)
			retryTimesMap.Store(record.Id, v.(int)-1)
			return
		}
		//没次数在defer中作为正常结束处理
	}

	reducerFunc := func(pipe <-chan LotteryResult, writer mr.Writer[SpinResult], cancel func(error)) {
		result := SpinResult{result: make([]LotteryResult, 0)}
		for r := range pipe {
			result.result = append(result.result, LotteryResult{
				recordId: r.recordId,
				success:  r.success,
				userId:   r.userId,
			})
		}
		writer.Write(result)
	}

	go func() {
		ticker := time.After(maxExecuteTime)
		select {
		case <-ticker:
			safeClose()
		}
	}()

	result, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(concurrentWorkerSize))
	failedRecordIds := make([]int64, 0)
	notifyUserIds := make([]int64, 0)
	for _, r := range result.result {
		if !r.success {
			failedRecordIds = append(failedRecordIds, r.recordId)
		}
		notifyUserIds = append(notifyUserIds, r.userId)
	}
	logx.WithContext(ctx).Infof("AutoLottery record: %v failed to auto lottery", failedRecordIds)
	if len(failedRecordIds) == 0 || time.Now().UnixMilli()-prom.Promotion.EventEnd >= promRetryMaxIdleTime {
		metaData, err := l.svcCtx.Dao.UserMetaDataDao().GetLatestByKey(ctx, getCompanyLatestPromIdKey(prom.Promotion.CompanyId))
		if err != nil {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v getLatestByKey", err)
			return
		}
		metaData.Key = getCompanyLatestPromIdKey(prom.Promotion.CompanyId)
		metaData.Value = fmt.Sprintf("%d", prom.PromotionId)

		err = l.svcCtx.Dao.UserMetaDataDao().Save(ctx, metaData)
		if err != nil {
			logx.WithContext(ctx).Infof("AutoLottery save user meta data err: %+v", err)
			return
		}
	}

	// 发websocket消息通知用户自动抽奖结束
	messageIdInt := idMaker.GenerateId()
	messageIdStr := strconv.FormatInt(messageIdInt, 10)

	msg := mqMsg.WsMessage{
		To:        notifyUserIds,
		Cmd:       "luckyWheelAutoSpinCompleted",
		MessageId: messageIdStr,
		SendTime:  time.Now().UnixMilli(),
	}
	data, _ := json.Marshal(msg)
	err = l.svcCtx.Kafka.Publish(mqMsg.TopicWsSend, &broker.Message{
		Body: data,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery publish popup err(%+v)", err)
		return
	}
	if len(notifyUserIds) > 10 {
		notifyUserIds = notifyUserIds[:10]
	}
	logx.WithContext(ctx).Infof("AutoLottery publish popup success, userIds:(%+v), messageId: %s", notifyUserIds, messageIdStr)
}

func (l *luckyWheelPromotion) preHandleUserSpinTimesRecords(ctx context.Context, promotionId int64, recordChan chan<- *model.UserSpinTimesRecord, currencyToPrizes map[string][]*model.LuckyWheelPrize) (int64, error) {

	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(ctx, &model.UserSpinTimesRecord{PromotionId: promotionId}, db.Where("residue_times > ?", 0), db.Groups("user_id"))
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.CountByModel err: %v", err)
		return 0, err
	}
	if count <= 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecordDao.CountByModel count: %v, auto lottery finished", count)
		return count, nil
	}

	go func() {
		defer close(recordChan)
		// 这里目的要先判断是否已经没有奖了，没有奖了就把所有用户剩余次数清空
		currencyToNoPrize := make(map[string]bool)
		for _, prizes := range currencyToPrizes {
			currencyToNoPrize[prizes[0].Currency] = instrument.IsPrizeOrTimesAllLimited(prizes)
		}
		var i int64
		for i = 0; i < count; i += pageSizeLimit {
			size := count - i
			if size > pageSizeLimit {
				size = pageSizeLimit
			}
			userSpinTimesRecords, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListUserIds(ctx, promotionId, int(size), int(i*pageSizeLimit))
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
	where := model.UserSpinTimesRecord{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	}
	spinsTimes, err := l.svcCtx.Dao.UserSpinTimesRecordDao().SumUsedTimesByModel(ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		logx.WithContext(ctx).Errorf("get user spins today failed, err: %v", err)
		return false, err
	}

	if int32(spinsTimes) < limit {
		return false, nil
	}

	return true, nil
}

func (l *luckyWheelPromotion) recordLog(ctx context.Context, record *model.UserSpinTimesRecord, companyId int64, oriTimes int32) error {
	//记录日志, todo: 414版本暂不记录
	//_ = instrument.RecordOperationLog(ctx, l.svcCtx, instrument.RecordLogContext{
	//	Origin:        map[string]interface{}{},
	//	Updated:       map[string]interface{}{},
	//	Action:        opsLog.ActionType_UPDATE,
	//	FirstModule:   opsLog.FirstModule_OPERATION,
	//	SecondModule:  "会员",
	//	ActionContent: "系统自动抽奖",
	//	RpcApi:        "promotion.AutoLottery",
	//	TargetUserId:  companyId,
	//})

	details := make([]*model.UserSpinTimesRecordDetail, 0, 2)
	details = append(details, &model.UserSpinTimesRecordDetail{
		UserId:        record.UserId,
		PromotionId:   record.PromotionId,
		Currency:      record.Currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery),
		Times:         oriTimes - record.ResidueTimes,
	})
	if record.ResidueTimes > 0 {
		details = append(details, &model.UserSpinTimesRecordDetail{
			UserId:        record.UserId,
			PromotionId:   record.PromotionId,
			Currency:      record.Currency,
			OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset),
			Times:         record.ResidueTimes,
		})
		record.ResidueTimes = 0
	}

	recordDao := l.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := l.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err := l.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err := detailRecordDao.Save(ctx, details...)
			if err != nil {
				return err
			}
			return nil
		},
		func() error {
			err := recordDao.Save(ctx, record)
			if err != nil {
				return err
			}
			return nil
		},
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery save user recordLog failed, err: %v", err)
		return err
	}

	return nil
}

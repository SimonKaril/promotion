package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	kafkaPlugin "git.168tzi.com/cash/common/plugin/mq/kafka"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

const (
	pageSizeLimit        = 500
	retryChannelSize     = 10000
	concurrentWorkerSize = 100
	maxRetryTimes        = 3
	maxExecuteTime       = 30 * time.Minute
	promRetryMaxIdleTime = 3600000 * 24
)

type LotteryResult struct {
	recordId int64
	success  bool
	userId   int64
}

type SpinResult struct {
	result []LotteryResult
}

type AutoLottery struct {
	svcCtx *svc.ServiceContext
}

func NewAutoLottery(svcCtx *svc.ServiceContext) *AutoLottery {
	return &AutoLottery{
		svcCtx: svcCtx,
	}
}
func isAutoLotteryKey(companyId, promId int64) string {
	return fmt.Sprintf("%d:%d:isAutoLottery", promId, companyId)
}

func userLotteryTimesKey(userId int64, currency string) string {
	return fmt.Sprintf("AutoLottery:%d:%s", userId, currency)
}

func (l *AutoLottery) Execute(ctx context.Context, prom *model.LuckyWheelPromotion, timezone string) {
	logx.WithContext(ctx).Infof("lucky wheel auto lottery execute: %+v", *prom)
	// 一次性拉取公司订单前缀，给本轮所有抽奖生成 NewUniqueKey 使用；时区已经由调度器传入，
	// 这里只关心 orderPrefix。失败时降级为空前缀，配合 timezone 仍能生成可用的订单号，
	// 避免阻塞整轮自动抽奖（DrawLuckyWheel 走 cashflow 时也是同样的降级策略）。
	orderPrefix := l.getCompanyOrderPrefix(ctx, prom.Promotion.CompanyId)
	// 获取奖品列表
	currencyToPrizes := l.getCurrencyToPrize(ctx, prom.Id, prom.PromotionId)
	// 获取有抽奖次数的用户并通过管道一个个处理
	recordChan := make(chan *model.UserSpinTimesRecord, pageSizeLimit)
	count, err := l.preHandleUserSpinTimesRecords(ctx, prom.PromotionId, recordChan, currencyToPrizes)
	if err != nil {
		logx.WithContext(ctx).Errorf("preHandleUserSpinTimesRecords err: %v, count: %d, promotionId: %d", err, count, prom.PromotionId)
		return
	}
	if count <= 0 {
		l.saveUserMeta(ctx, prom.Promotion.CompanyId, prom.PromotionId)
		return
	}
	time.Sleep(3 * time.Second)
	// 通过接收管道和一个重试管道处理用户的抽奖次数，接收管道是一次性的，重试管道会多次重试抽奖
	var sendCount int64
	userIdToLotteryTimes := make(map[string]int32)
	retryChan := make(chan *model.UserSpinTimesRecord, retryChannelSize)
	generateFunc := func(source chan<- *model.UserSpinTimesRecord) {
		for record := range recordChan {
			sendCount++
			userIdToLotteryTimes[userLotteryTimesKey(record.UserId, record.Currency)] = record.ResidueTimes
			select {
			case source <- record:
			case <-ctx.Done():
				logx.WithContext(ctx).Errorf("AutoLottery error context canceled while sending record to source, record: %+v", record)
				return
			}
		}
		if sendCount == 0 {
			return
		}
		for record := range retryChan {
			select {
			case source <- record:
			case <-ctx.Done():
				logx.WithContext(ctx).Errorf("AutoLottery error context canceled while sending retry record to source, record: %+v", record)
				return
			}
		}
	}
	//所有用户都抽完或者超时就关闭管道
	safeClose := sync.OnceFunc(func() {
		logx.WithContext(ctx).Infof("safe close channel")
		close(retryChan)
	})
	go func() {
		ticker := time.After(maxExecuteTime)
		select {
		case <-ticker:
			safeClose()
		}
	}()
	//给每个用户抽奖
	mapperFunc := l.getUserSpinTimesRecordHandler(RecordHandlerCtx{
		currencyToPrizes:     currencyToPrizes,
		sendCount:            &sendCount,
		safeClose:            safeClose,
		retryChan:            retryChan,
		userIdToLotteryTimes: userIdToLotteryTimes,
		prom:                 prom,
		timezone:             timezone,
		orderPrefix:          orderPrefix,
		ctx:                  ctx,
	})
	// 得到每个用户抽奖的结果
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
	result, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(concurrentWorkerSize))
	// 处理每个用户的抽奖结果
	l.handleAutoLotteryResult(ctx, &result, prom)
}

func (l *AutoLottery) getCurrencyToPrize(ctx context.Context, referId, promotionId int64) map[string][]*model.LuckyWheelPrize {
	//获取奖品列表
	currencyToPrizes := make(map[string][]*model.LuckyWheelPrize)
	prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByModel(ctx, &model.LuckyWheelPrize{PromotionReferId: referId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get lucky wheel prize failed, err: %v", err)
	}
	if len(prizes) == 0 {
		logx.WithContext(ctx).Infof("no prize record, promotionId: %d", promotionId)
	}
	for _, prize := range prizes {
		currencyToPrizes[prize.Currency] = append(currencyToPrizes[prize.Currency], prize)
	}

	return currencyToPrizes
}

type RecordHandlerCtx struct {
	currencyToPrizes     map[string][]*model.LuckyWheelPrize
	sendCount            *int64
	safeClose            func()
	retryChan            chan *model.UserSpinTimesRecord
	userIdToLotteryTimes map[string]int32
	prom                 *model.LuckyWheelPromotion
	timezone             string
	// orderPrefix 是每轮自动抽奖统一取一次的公司订单前缀，避免在每一笔 spin 里都打 system RPC。
	// 配合 timezone 给 promotion_transaction.NewUniqueKey 用，下游 cashflow.GrantPromotion
	// 拿这个值作 TransactionId；为空时降级为纯时区订单号，cashflow 侧仍然能落账。
	orderPrefix string
	ctx         context.Context
}

func (l *AutoLottery) preHandleUserSpinTimesRecords(ctx context.Context, promotionId int64, recordChan chan<- *model.UserSpinTimesRecord, currencyToPrizes map[string][]*model.LuckyWheelPrize) (int64, error) {
	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(ctx, &model.UserSpinTimesRecord{PromotionId: promotionId}, db.Where("residue_times > ?", 0), db.Groups("user_id"), db.Groups("currency"))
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
		pageSize := int64(pageSizeLimit)
		for i = 0; i < count; i += pageSize {
			size := pageSize
			if remaining := count - i; remaining < pageSize {
				size = remaining
			}
			userSpinTimesRecords, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListUserIds(ctx, promotionId, int(size), int(i))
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

func (l *AutoLottery) getUserSpinTimesRecordHandler(rCtx RecordHandlerCtx) func(record *model.UserSpinTimesRecord, writer mr.Writer[LotteryResult], cancel func(error)) {
	ctx, sendCount, safeClose, retryChan, currencyToPrizes, userIdToLotteryTimes, prom, timezone, orderPrefix := rCtx.ctx, rCtx.sendCount, rCtx.safeClose, rCtx.retryChan, rCtx.currencyToPrizes, rCtx.userIdToLotteryTimes, rCtx.prom, rCtx.timezone, rCtx.orderPrefix

	var lock sync.Mutex
	var retryTimesMap sync.Map
	var finishedCount int64

	return func(record *model.UserSpinTimesRecord, writer mr.Writer[LotteryResult], cancel func(error)) {
		defer func() {
			if r := recover(); r != nil {
				logx.WithContext(ctx).Errorf("AutoLottery error mapper panic recovered: %v, record=%+v", r, record)
			}
		}()

		finishRecordFunc := func(record *model.UserSpinTimesRecord, success bool) {
			lock.Lock()
			defer lock.Unlock()
			safeWrite(writer, LotteryResult{record.Id, success, record.UserId}, ctx)
			finishedCount++
			logx.WithContext(ctx).Debugf("finished count: %d prom:%d", finishedCount, record.PromotionId)
			if finishedCount >= *sendCount {
				safeClose()
			}
			go l.recordLog(ctx, record, prom.Promotion.CompanyId, userIdToLotteryTimes[userLotteryTimesKey(record.UserId, record.Currency)])
		}
		//每个用户抽奖失败了重试 maxRetryTimes 次
		if _, ok := retryTimesMap.Load(record.Id); !ok {
			retryTimesMap.Store(record.Id, 0)
		}
		//给每个用户加锁避免并发问题, 在减少次数发奖励之后在释放锁
		concurrentLock := l.svcCtx.RDLSource.DrawLuckyWheelDL(record.UserId, record.PromotionId, record.Currency)
		releaseLockFunc := func() {
			release, err := concurrentLock.ReleaseCtx(ctx)
			if err != nil {
				logx.WithContext(ctx).Errorf("AutoLottery err: lock.ReleaseCtx err: %v release: %d record:%+v", err, release, *record)
			}
			if record.ResidueTimes == 0 {
				finishRecordFunc(record, true)
				return
			}
			v, _ := retryTimesMap.Load(record.Id)
			retryTimes := v.(int)
			retryTimesMap.Store(record.Id, retryTimes+1)
			if retryTimes+1 >= maxRetryTimes { //todo: ? 如何区分次数超时了、触发限制和没有奖项了，暂时不用区分
				finishRecordFunc(record, false)
				return
			}

			select {
			case retryChan <- record:
			case <-ctx.Done():
				logx.WithContext(ctx).Errorf("AutoLottery error mapper stopped, ctx canceled while sending retry recordId=%d", record.Id)
			}
		}
		defer releaseLockFunc()
		awarded, err := concurrentLock.AcquireCtx(ctx)
		if err != nil || !awarded {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %v record:%+v", err, awarded, *record)
			return
		}
		tempPrizes := currencyToPrizes[record.Currency]
		prize := instrument.Spin(&tempPrizes)
		if prize == nil {
			logx.WithContext(ctx).Errorf("AutoLottery err: all prize is over award limit, promotionId: %d", prom.PromotionId)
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
			logx.WithContext(ctx).Errorf("AutoLottery err: user: +%v trigger award limited: %d", *record, limited)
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
		// 事务操作, 确认奖励是否足够，记录用户抽奖记录, 记录奖励金 todo: 毫秒级，并发操作可能导致转盘抽奖这三个值构成的transactionId并不具有唯一性
		transactionId := instrument.GetLuckyWheelPromotionTransactionId(record.UserId, record.PromotionId, prize.Id)
		// NewUniqueKey 在 spin 命中后实时生成（带公司订单前缀 + 用户时区），
		// 与 DrawLuckyWheel 走 cashflow 时使用的订单号格式保持一致；
		// 下游 LuckyWheelPromotionDisbursementWorkflow 取该值作为 GrantPromotion 的 TransactionId
		newUniqueKey := idMaker.GenerateOrderIdNumberWithPrefix(orderPrefix, timezone)
		logx.WithContext(ctx).Infof("AutoLottery transactionId: %v newUniqueKey: %v", transactionId, newUniqueKey)
		awarded, err = l.svcCtx.Dao.LuckWheelPrizeDao().AwardPrizeForAutoLottery(ctx, prize.Id, conditionId, prom.Promotion.CompanyId, transactionId, newUniqueKey, record, prize)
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
			Header: map[string]string{
				kafkaPlugin.ShardKey: strconv.FormatInt(record.UserId, 10),
			},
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
}

func (l *AutoLottery) handleAutoLotteryResult(ctx context.Context, result *SpinResult, prom *model.LuckyWheelPromotion) {
	failedRecordIds := make([]int64, 0)
	notifyUserIds := make([]int64, 0)
	for _, r := range result.result {
		if !r.success {
			failedRecordIds = append(failedRecordIds, r.recordId)
		}
		notifyUserIds = append(notifyUserIds, r.userId)
	}
	logx.WithContext(ctx).Infof("AutoLottery record: %v failed to auto lottery", failedRecordIds)
	// 每个活动重试最多N次，超时直接判定抽奖完成
	if len(failedRecordIds) == 0 || time.Now().UnixMilli()-prom.Promotion.EventEnd > promRetryMaxIdleTime {
		l.saveUserMeta(ctx, prom.Promotion.CompanyId, prom.PromotionId)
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
	err := l.svcCtx.Kafka.Publish(mqMsg.TopicWsSend, &broker.Message{
		Body: data,
		Header: map[string]string{
			kafkaPlugin.ShardKey: strconv.FormatInt(prom.PromotionId, 10),
		},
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

func (l *AutoLottery) CheckUserTriggerAwardLimited(ctx context.Context, userId int64, currency, timezone string, prom *model.LuckyWheelPromotion) (limited int, err error) {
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

func (l *AutoLottery) isDrawPermittedByLimitAward(ctx context.Context, userId, promotionId int64, currency string, start, end int64, limit int32) (bool, error) {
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

// getCompanyOrderPrefix 一次性拉取公司订单前缀，给本轮自动抽奖生成 promotion_transaction.NewUniqueKey 使用。
// 失败时返回空串：调用方仍可用 idMaker 生成纯时区订单号，整轮自动抽奖不被一个 RPC 错误阻断。
func (l *AutoLottery) getCompanyOrderPrefix(ctx context.Context, companyId int64) string {
	resp, err := system.NewSystemClient(l.svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(ctx, &system.GetCompanyBasicInfoRequest{CompanyId: companyId})
	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery GetCompanyBasicInfo err: %v companyId(%d)", err, companyId)
		return ""
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("AutoLottery GetCompanyBasicInfo resp err: %+v companyId(%d)", resp.BaseResp, companyId)
		return ""
	}
	if resp.CompanyBasicInfo == nil {
		return ""
	}
	return resp.CompanyBasicInfo.OrderPrefix
}

func (l *AutoLottery) saveUserMeta(ctx context.Context, companyId, promotionId int64) {
	metaData := &model.UserMetaData{}
	metaData.Key = isAutoLotteryKey(companyId, promotionId)
	metaData.Value = fmt.Sprintf("%d", promotionId)

	err := l.svcCtx.Dao.UserMetaDataDao().Save(ctx, metaData)
	if err != nil {
		logx.WithContext(ctx).Infof("AutoLottery save user meta data err: %+v", err)
	}
}

func (l *AutoLottery) recordLog(ctx context.Context, record *model.UserSpinTimesRecord, companyId int64, oriTimes int32) error {
	logx.WithContext(ctx).Infof("AutoLottery start record log: %+v companyId: %d oriTimes: %d", record, companyId, oriTimes)
	transactions, err := l.svcCtx.Dao.PromotionTransactionDao().ListWithScope(ctx,
		db.Where("user_id", record.UserId),
		db.Where("promotion_id", record.PromotionId),
		db.Where("currency", record.Currency),
		db.Where("`key`", promotion.PromotionType_PromotionTypeLuckyWheel),
		db.Where("`source`", promEnum.PromotionAwardSourceAutoSpin),
	)

	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery list promotion log failed, err: %v", err)
	} else {
		rewards := make([]string, 0, len(transactions))
		for _, t := range transactions {
			rewards = append(rewards, fmt.Sprintf("%d:%s-%.2f", t.ConditionCurrencyId, t.Currency, t.Amount.InexactFloat64()))
		}

		_ = instrument.RecordOperationLog(ctx, l.svcCtx, instrument.RecordLogContext{
			Origin:        map[string]interface{}{"抽奖次数": fmt.Sprintf("%s:%d", record.Currency, oriTimes)},
			Updated:       map[string]interface{}{"抽奖次数": fmt.Sprintf("%s:0", record.Currency), "奖项": rewards},
			Action:        opsLog.ActionType_UPDATE,
			FirstModule:   opsLog.FirstModule_OPERATION,
			SecondModule:  "会员",
			ActionContent: "系统自动抽奖",
			RpcApi:        "promotion.AutoLottery",
			TargetUserId:  record.UserId,
			PassFetch:     true,
			OperatorID:    companyId,
		})
	}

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
	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			err := detailRecordDao.Save(ctx, details...)
			if err != nil {
				return err
			}
			return nil
		},
		func(ctx context.Context) error {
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

func safeWrite(writer mr.Writer[LotteryResult], v LotteryResult, ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			logx.WithContext(ctx).Errorf("Auto Lottery error safeWrite panic recovered: %v, value=%+v", r, v)
		}
	}()
	writer.Write(v)
}

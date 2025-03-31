package scheduledTask

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"sync"
	"time"
)

type luckyWheelPromotion struct {
	svcCtx *svc.ServiceContext
}

func (l *luckyWheelPromotion) run() {
	if time.Now().Hour() != 0 || time.Now().Minute() > 0 {
		return
	}
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	proms := l.listAvailableLuckyWheelPromotion(ctx, time.Now().UnixMilli())
	for _, p := range proms {
		if !p.Promotion.AutoLottery {
			continue
		}
		l.execute(ctx, &p)
	}
}

func (l *luckyWheelPromotion) listAvailableLuckyWheelPromotion(ctx context.Context, happenedTime int64) []model.LuckyWheelPromotion {
	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(ctx,
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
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

const (
	pageSizeLimit        = 100000
	concurrentWorkerSize = 100
	maxRetryTimes        = 3
)

func (l *luckyWheelPromotion) execute(ctx context.Context, prom *model.LuckyWheelPromotion) {
	//获取奖品列表
	prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByModel(ctx, &model.LuckyWheelPrize{PromotionReferId: prom.Id})
	if err != nil {
		logx.WithContext(ctx).Errorf("get lucky wheel prize failed, err: %v", err)
		return
	}
	if len(prizes) == 0 {
		logx.WithContext(ctx).Infof("no prize record, referId: %d", prom.Id)
		return
	}
	currencyToPrizes := make(map[string][]*model.LuckyWheelPrize)
	for _, prize := range prizes {
		prize := prize
		currencyToPrizes[prize.Currency] = append(currencyToPrizes[prize.Currency], prize)
	}

	recordChan := make(chan *model.UserSpinTimesRecord, pageSizeLimit)
	err = l.preHandleUserSpinTimesRecords(ctx, prom.PromotionId, recordChan, currencyToPrizes)
	if err != nil {
		return
	}
	time.Sleep(5 * time.Second)
	generateFunc := func(source chan<- *model.UserSpinTimesRecord) {
		for record := range recordChan {
			source <- record
		}
	}

	var retryTimes sync.Map
	//给每个用户抽奖
	mapperFunc := func(record *model.UserSpinTimesRecord, writer mr.Writer[int64], cancel func(error)) {
		//每个用户抽奖失败了重试 maxRetryTimes 次
		if v, ok := retryTimes.Load(record.Id); !ok {
			retryTimes.Store(record.Id, 0)
		} else {
			v := v.(int)
			retryTimes.Store(record.Id, v+1)
			if v+1 >= maxRetryTimes {
				writer.Write(record.Id)
				return
			}
		}

		//给每个用户加锁避免并发问题, 在减少次数发奖励之后在释放锁
		lock := l.svcCtx.RDLSource.DrawLuckyWheelDL(record.UserId, record.PromotionId)
		releaseLockFunc := func() {
			release, err := lock.ReleaseCtx(context.WithoutCancel(ctx))
			if err == nil && release {
				recordChan <- record
			}
		}
		awarded, err := lock.AcquireCtx(ctx)
		if err != nil || !awarded {
			logx.WithContext(ctx).Errorf("AutoLottery err: %+v awarded: %v", err, awarded)
			releaseLockFunc()
			return
		}

		prize := instrument.Spin(prizes)
		if prize == nil {
			record.ResidueTimes = 0
			err := l.svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, record)
			if err != nil {
				releaseLockFunc()
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.Save err: %v", err)
			}
			retryTimes.Store(record.Id, maxRetryTimes)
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
			//更新prize的数据表示该prize已经没法中奖了，让该用户重新去抽奖
			if record.ResidueTimes == 0 {
				retryTimes.Store(record.Id, maxRetryTimes)
			} else {
				v, _ := retryTimes.Load(record.Id)
				retryTimes.Store(record.Id, v.(int)-1)
				releaseLockFunc()
			}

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

		writer.Write(0)
	}

	reducerFunc := func(pipe <-chan int64, writer mr.Writer[[]int64], cancel func(error)) {
		failedIds := make([]int64, 0, len(pipe))
		for id := range pipe {
			failedIds = append(failedIds, id)
		}
		writer.Write(failedIds)
	}

	go func() {
		ticker := time.After(30 * time.Minute)
		select {
		case <-ticker:
			close(recordChan)
		}
	}()

	ids, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(concurrentWorkerSize))
	logx.WithContext(ctx).Infof("record: %v failed to auto lottery", ids)
}

func (l *luckyWheelPromotion) preHandleUserSpinTimesRecords(ctx context.Context, promotionId int64, recordChan chan<- *model.UserSpinTimesRecord, currencyToPrizes map[string][]*model.LuckyWheelPrize) error {
	nowTimestamp := time.Now().UnixMilli()
	lastDayTimestamp := time.Now().Sub(time.UnixMilli(nowTimestamp - 24*time.Hour.Milliseconds())).Milliseconds()
	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(ctx, nil, db.CreateTimeBetweenScope(lastDayTimestamp, nowTimestamp))
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.CountByModel err: %v", err)
		return err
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

	return nil
}

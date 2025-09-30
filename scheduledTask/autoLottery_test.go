package scheduledTask

import (
	"context"
	"flag"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"math/rand"
	"testing"
	"time"
)

var configFile = flag.String("f", "../etc/local.yaml", "the config file")

func TestSchedule(t *testing.T) {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	luckyWheel := luckyWheelPromotion{
		svcCtx: svcCtx,
	}
	for i := 0; i < 10; i++ {
		for j := 0; j < 10; j++ {
			createTestRecord(svcCtx, ctx, int64(i+1), rand.Int31n(3)+5, t, int64(j+1))
		}
	}

	proms := luckyWheel.listLatestLuckyWheelPromotion(ctx)

	for _, p := range proms { // 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间
		logx.WithContext(ctx).Infof("luckyWheelPromotion will execute prom: %+v", p)
		// 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间，如果活动被删除了则不适用此规则
		if p.DeleteTime == 0 && ((p.Extra.Data().DrawEndTime > 0 && p.Extra.Data().DrawEndTime >= time.Now().UnixMilli()) ||
			p.Promotion.EventEnd >= time.Now().UnixMilli()) {
			continue
		}

		if !p.Promotion.AutoLottery {
			continue
		}

		logic.NewAutoLottery(svcCtx).Execute(ctx, &p, "Asia/Shanghai")
	}
}

func createTestRecord(svcCtx *svc.ServiceContext, ctx context.Context, userId int64, times int32, t *testing.T, day int64) {
	start, end := instrument.GetStartAndEndOfTodayByTimezone("Asia/Shanghai")
	start, end = start-24*day*3600*1000, end-24*day*3600*1000
	if r, err := svcCtx.Dao.UserSpinTimesRecordDao().ListByUserIds(ctx, []int64{userId}, 1, db.CreateTimeBetweenScope(start, end)); len(r) == 0 {
		if err != nil {
			t.Fatal(err)
			return
		}
		m := &model.UserSpinTimesRecord{UserId: userId, ResidueTimes: times, SystemGiftTimes: times, PromotionId: 1, Currency: "CNY"}
		m.CreateTime = start + time.Hour.Milliseconds()
		m.CreateDate = time.Now()
		err := svcCtx.Dao.UserSpinTimesRecordDao().Create(ctx, m)
		if err != nil {
			t.Fatal(err)
			return
		}

		m2 := &model.UserSpinTimesRecord{UserId: userId, ResidueTimes: times, SystemGiftTimes: times, PromotionId: 1, Currency: "USDT"}
		m2.CreateTime = start + time.Hour.Milliseconds()
		m2.CreateDate = time.Now()
		err = svcCtx.Dao.UserSpinTimesRecordDao().Create(ctx, m2)
		if err != nil {
			t.Fatal(err)
			return
		}

		return
	} else {
		for _, record := range r {
			record.ResidueTimes = times
			record.SystemGiftTimes = times
			err := svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, record)
			if err != nil {
				t.Fatal(err)
				return
			}
			return
		}
	}
}

package scheduledTask

import (
	"context"
	"errors"
	"flag"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/conf"
	"gorm.io/gorm"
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
	for i := 0; i < 100; i++ {
		createTestRecord(svcCtx, ctx, int64(i+1), rand.Int31n(5)+3, t)
	}

	proms := luckyWheel.listLatestLuckyWheelPromotion(ctx)
	for _, p := range proms {
		luckyWheel.execute(ctx, &p)
	}
}

func createTestRecord(svcCtx *svc.ServiceContext, ctx context.Context, userId int64, times int32, t *testing.T) int64 {
	start, end := instrument.GetStartAndEndOfTodayByTimezone("")
	if r, err := svcCtx.Dao.UserSpinTimesRecordDao().GetByModel(ctx, &model.UserSpinTimesRecord{UserId: userId}, db.CreateTimeBetweenScope(start, end)); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			m := &model.UserSpinTimesRecord{UserId: userId, ResidueTimes: times, PromotionId: 1, Currency: "CNY"}
			m.CreateTime = start + time.Hour.Milliseconds()
			err := svcCtx.Dao.UserSpinTimesRecordDao().Create(ctx, m)
			if err != nil {
				t.Fatal(err)
				return 0
			}

			return m.Id
		} else {
			r.ResidueTimes = times
			err := svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, r)
			if err != nil {
				t.Fatal(err)
				return 0
			}
			return r.Id
		}
	} else {
		r.ResidueTimes = times
		err := svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, r)
		if err != nil {
			t.Fatal(err)
			return 0
		}
		return r.Id
	}
}

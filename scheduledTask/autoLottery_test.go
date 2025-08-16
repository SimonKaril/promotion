package scheduledTask

import (
	"context"
	"flag"
	"math/rand"
	"testing"
	"time"

	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"

	"github.com/zeromicro/go-zero/core/conf"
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
		for j := 0; j < 3; j++ {
			createTestRecord(svcCtx, ctx, int64(i+1), rand.Int31n(3)+5, t, int64(j+1))
		}
	}

	proms := luckyWheel.listLatestLuckyWheelPromotion(ctx)

	companyIds := make([]int64, 0, len(proms))
	for _, p := range proms {
		companyIds = append(companyIds, p.Promotion.CompanyId)
	}
	companyIds = utils.UniqueSlice(companyIds)
	companyIdToLatestPromId := luckyWheel.listLatestCompanyPromotionId(ctx, &companyIds)

	for _, p := range proms { // 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间
		if (p.Extra.Data().DrawEndTime > 0 && p.Extra.Data().DrawEndTime >= time.Now().UnixMilli()) ||
			p.Promotion.EventEnd >= time.Now().UnixMilli() {
			continue
		}

		if !p.Promotion.AutoLottery {
			continue
		}

		if id, ok := companyIdToLatestPromId[p.Promotion.CompanyId]; ok && p.PromotionId <= id {
			continue
		}

		logic.NewAutoLottery(svcCtx).Execute(ctx, &p, "Asia/Shanghai")
	}
}

func createTestRecord(svcCtx *svc.ServiceContext, ctx context.Context, userId int64, times int32, t *testing.T, day int64) int64 {
	start, end := instrument.GetStartAndEndOfTodayByTimezone("Asia/Shanghai")
	start, end = start-24*day*3600*1000, end-24*day*3600*1000
	if r, err := svcCtx.Dao.UserSpinTimesRecordDao().GetByModel(ctx, &model.UserSpinTimesRecord{UserId: userId, PromotionId: 1}, db.CreateTimeBetweenScope(start, end)); r.Id == 0 {
		if err != nil {
			t.Fatal(err)
			return 0
		}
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
}

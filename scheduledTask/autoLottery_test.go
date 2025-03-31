package scheduledTask

import (
	"context"
	"flag"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/conf"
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
	err := svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, &model.UserSpinTimesRecord{Id: 1, UserId: 1, ResidueTimes: 10, PromotionId: 1, Currency: "CNY"})
	if err != nil {
		return
	}
	err = svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, &model.UserSpinTimesRecord{Id: 2, UserId: 2, ResidueTimes: 10, PromotionId: 1, Currency: "CNY"})
	if err != nil {
		return
	}

	proms := luckyWheel.listAvailableLuckyWheelPromotion(ctx, time.Now().UnixMilli())
	for _, p := range proms {
		luckyWheel.execute(ctx, &p)
	}
}

package instrument

import (
	"context"
	"flag"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/conf"
	"testing"
)

func TestGetStartAndEndOfDaysByTimezone(t *testing.T) {
	start, end :=
		GetStartAndEndOfTodayByTimezone("Asia/Shanghai")
	t.Log(start, end)
}

func TestRecordOperationLog(t *testing.T) {
	var configFile = flag.String("f", "../etc/local.yaml", "the config file")

	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	RecordOperationLog(ctx, svcCtx, RecordLogContext{
		Origin:        map[string]interface{}{"ResidueTimes": "USDT:2", "PrizeId": 0},
		Updated:       map[string]interface{}{"ResidueTimes": "USDT:1", "PrizeId": 1},
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "会员",
		ActionContent: "手动修改抽奖次数",
		RpcApi:        "promotion.ChangeUserLotteryTimes",
		TargetUserId:  1,
	})

	RecordOperationLog(ctx, svcCtx, RecordLogContext{
		Origin:        map[string]interface{}{"ResidueTimes": "USDT:2", "Remark": "111111"},
		Updated:       map[string]interface{}{"ResidueTimes": "USDT:2", "Remark": "111111"},
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "会员",
		ActionContent: "手动修改抽奖次数",
		RpcApi:        "promotion.ChangeUserLotteryTimes",
		TargetUserId:  1,
		PassFetch:     true,
	})
}

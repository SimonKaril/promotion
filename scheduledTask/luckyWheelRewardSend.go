package scheduledTask

import (
	"git.168tzi.com/cash/promotion/internal/svc"
)

type LuckyWheelRewardManger struct {
	svcCtx *svc.ServiceContext
}

func (l *LuckyWheelRewardManger) run() {
	//ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
	//	TraceID: instrument.RandString(32),
	//	SpanID:  instrument.RandString(16),
	//})
	////获取所有参加转盘活动的用户
	//
}

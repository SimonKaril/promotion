package scheduledTask

import (
	"context"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/logx"
	"time"
)

type signInPromotionTask struct {
	svcCtx *svc.ServiceContext
}

func (l *signInPromotionTask) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
		TraceID: instrument.RandString(32),
		SpanID:  instrument.RandString(16),
	})
	logx.WithContext(ctx).Infof("signInPromotionTask run at %v", time.Now().String())
	//获取record中为0或3的用户，判断最近一次周期的数据，失败的任务放到redis里定时去查
	records, err := l.svcCtx.Dao.SignInRecordDao().GetNotGenerateData(ctx)
	if err != nil {
		logx.WithContext(ctx).Infof("signInPromotionTask GetNotGenerateData error: %v", err)
		return
	}
	if len(records) == 0 {
		logx.WithContext(ctx).Infof("signInPromotionTask GetNotGenerateData no result")
		return
	}
	logic.NewSignInCronJob(l.svcCtx).Execute(ctx, records, false)
}

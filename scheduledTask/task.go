package scheduledTask

import (
	"git.168tzi.com/cash/common/mq/kafka"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/logx"
	"time"
)

const taskInterval = time.Minute * 5
const luckyWheelTaskInterval = time.Minute * 10

func InitScheduledTask(svcCtx *svc.ServiceContext) {
	invitePromotionTask(svcCtx)
}

func invitePromotionTask(svcCtx *svc.ServiceContext) {
	_bk, err := kafka.NewKafkaBroker(svcCtx.Config.Kafka.Address, kafka.PttRandom, kafka.CnmNewest)
	if err != nil {
		logx.Errorf("init kafka broker err (%v)", err)
		panic(0)
	}
	invite := invitePromotion{
		svcCtx:      svcCtx,
		kafkaBroker: _bk,
	}
	go func() {
		for {
			startTime := time.Now()
			logx.Infof("invite promotion task start at %v", startTime.String())
			invite.run()
			elapsedTime := time.Since(startTime)
			logx.Infof("invite promotion task completed within duration %v", elapsedTime.String())
			duration := elapsedTime + taskInterval

			select {
			case <-time.After(duration):
			}

		}
	}()
}

func LuckyWheelPromotionTask(svcCtx *svc.ServiceContext) {
	luckyWheel := luckyWheelPromotion{
		svcCtx: svcCtx,
	}

	logx.Infof("luckyWheel promotion task start at %v", time.Now().String())
	if svcCtx.Config.Cronjob.SignInFastGenerate {
		luckyWheel.run()
	} else {
		instrument.SafeRun(luckyWheel.run)
	}
	elapsedTime := time.Since(time.Now())
	logx.Infof("luckyWheel promotion task completed within duration %v", elapsedTime.String())
}

func SignInPromotionTask(svcCtx *svc.ServiceContext) {
	signIn := signInPromotionTask{
		svcCtx: svcCtx,
	}
	logx.Infof("sign in promotion task start at %v", time.Now().String())
	if svcCtx.Config.Cronjob.SignInFastGenerate {
		signIn.run()
	} else {
		instrument.SafeRun(signIn.run)
	}
	elapsedTime := time.Since(time.Now())
	logx.Infof("sign in promotion task completed within duration %v", elapsedTime.String())
}

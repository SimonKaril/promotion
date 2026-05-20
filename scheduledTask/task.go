package scheduledTask

import (
	"math/rand"
	"time"

	"git.168tzi.com/cash/common/mq/kafka"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/logx"
)

const taskInterval = time.Minute * 5
const luckyWheelTaskInterval = time.Minute * 10

// taskStartJitter 每次进入定时任务前 sleep 一个 [10s, 60s] 之间的随机值，
// 用来错开多 pod 在 cron 整点（HH:00, HH:05, ...）的同步触发，
// 把 5 分钟窗口里的 acquire / 实际执行从"同一秒共振"摊到"60s 内分布"。
// 配合任务级 redis 锁使用：先 jitter 再 acquire，先 wake 的 pod 抢到锁，
// 后 wake 的 pod 直接 skip。
func taskStartJitter() time.Duration {
	return time.Duration(10+rand.Intn(51)) * time.Second
}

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

	// runOnce 每次循环里以"试一下、拿不到就跳过"的方式获取任务级锁，
	// 拿到锁的那个 pod 才真正跑 invite.run()，其他 pod 直接 skip 这一轮，
	// 防止多 pod 同时对 invite 全表扫描
	runOnce := func() {
		jitter := taskStartJitter()
		logx.Infof("invite promotion task jitter sleep %v before acquire", jitter)
		time.Sleep(jitter)

		lock := svcCtx.RDLSource.InvitePromotionTaskDL()
		acquired, err := lock.Acquire()
		if err != nil {
			logx.Errorf("invite promotion task acquire lock err: %v", err)
			return
		}
		if !acquired {
			logx.Infof("invite promotion task already running on another pod, skip")
			return
		}
		defer func() {
			if _, rErr := lock.Release(); rErr != nil {
				logx.Errorf("invite promotion task release lock err: %v", rErr)
			}
		}()

		invite.run()
	}

	go func() {
		for {
			startTime := time.Now()
			logx.Infof("invite promotion task start at %v", startTime.String())
			runOnce()
			elapsedTime := time.Since(startTime)
			logx.Infof("invite promotion task completed within duration %v", elapsedTime.String())
			duration := elapsedTime + taskInterval

			select {
			case <-time.After(duration):
			case <-svcCtx.InviteWakeCh:
				logx.Infof("invite promotion task woken early by subscriber threshold signal")
			}

		}
	}()
}

func LuckyWheelPromotionTask(svcCtx *svc.ServiceContext) {
	jitter := taskStartJitter()
	logx.Infof("luckyWheel promotion task jitter sleep %v before acquire", jitter)
	time.Sleep(jitter)

	// 防止多 pod 同时跑同一份开奖任务造成 MySQL/Redis 共振尖刺。
	lock := svcCtx.RDLSource.LuckyWheelAutoSpinTaskDL()
	acquired, err := lock.Acquire()
	if err != nil {
		logx.Errorf("luckyWheel promotion task acquire lock err: %v", err)
		return
	}
	if !acquired {
		logx.Infof("luckyWheel promotion task already running on another pod, skip")
		return
	}
	defer func() {
		if _, rErr := lock.Release(); rErr != nil {
			logx.Errorf("luckyWheel promotion task release lock err: %v", rErr)
		}
	}()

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
	jitter := taskStartJitter()
	logx.Infof("sign in promotion task jitter sleep %v before run", jitter)
	time.Sleep(jitter)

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

func BulkRewardsPromotionTask(svcCtx *svc.ServiceContext) {
	t := bulkRewardsPromotionTask{svcCtx: svcCtx}
	logx.Infof("bulkRewards scheduled task start at %v", time.Now().String())
	instrument.SafeRun(t.run)
	logx.Infof("bulkRewards scheduled task finished at %v", time.Now().String())
}

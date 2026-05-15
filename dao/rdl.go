package dao

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"time"
)

const (
	autoLotteryKey                  = "cash:promotion:luckyWheel:autoLottery:%d"
	luckyWheelAutoSpinTaskLockKey   = "cash:promotion:luckyWheel:autoSpin:task:lock"
	invitePromotionTaskLockKey      = "cash:promotion:invite:task:lock"
	signInTaskLockKey               = "cash:promotion:signIn:cronjob"
	drawLockKey                     = "cash:promotion:luckyWheel:rdl:user:%d:%d:%s"
	participationLockKey            = "cash:promotion:participation:rdl:user:%d:promotionId%d"
	grantLotteryTimesLockKey        = "cash:promotion:luckyWheel:grantLotteryTimes:%d"
	grantLotteryTimesForUserLockKey = "cash:promotion:luckyWheel:grantLotteryTimes:promotionId:%d:userId:%d"
	disbursementPrize               = "cash:promotion:luckyWheel:disbursementPrize:%d:%d"
)

type RDLSource struct {
	store *redis.Redis
}

func NewRDLSource(store *redis.Redis) *RDLSource {
	return &RDLSource{store: store}
}

func (r *RDLSource) DrawLuckyWheelDL(userId, promotionId int64, currency string) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(drawLockKey, userId, promotionId, currency))
	lock.SetExpire(10)
	return lock
}

func (r *RDLSource) AutoLotteryWheelDL(promotionId int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(autoLotteryKey, promotionId))
	lock.SetExpire(30 * 60)
	return lock
}

// LuckyWheelAutoSpinTaskDL 守卫 LuckyWheelPromotionTask 这个 cron 任务自身，
// 防止多个 promotion pod 在 "*/5 * * * *" 触发时并发跑同一份扫表 + 开奖逻辑。
// 过期时间 10 分钟，留出充足余量覆盖 5 分钟的 cron 周期；
// 如果 pod 在持锁期间崩溃，最多空等 10 分钟下一次执行就能继续。
func (r *RDLSource) LuckyWheelAutoSpinTaskDL() *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, luckyWheelAutoSpinTaskLockKey)
	lock.SetExpire(10 * 60)
	return lock
}

// InvitePromotionTaskDL 守卫 invitePromotionTask 那个常驻 goroutine 死循环，
// 防止多个 promotion pod 同时扫 invite 全表
// 过期时间 15 分钟（cron 间隔 5 分钟，预留 3× 余量覆盖单轮可能的长尾耗时）。
func (r *RDLSource) InvitePromotionTaskDL() *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, invitePromotionTaskLockKey)
	lock.SetExpire(15 * 60)
	return lock
}

// SignInTaskDL 守卫 SignInPromotionTask 这个 cron 任务自身。
// 沿用历史 lockKey "cash:promotion:signIn:cronjob"，但 TTL 从 CommonLock 默认的 10s
// 提到 5 分钟，避免 SignIn 任务跑超 10s 时 lock 被 TTL 切掉、第二个 pod 抢到锁并发跑。
func (r *RDLSource) SignInTaskDL() *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, signInTaskLockKey)
	lock.SetExpire(5 * 60)
	return lock
}

func (r *RDLSource) GrantLotteryTimesLock(promotionId int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(grantLotteryTimesLockKey, promotionId))
	lock.SetExpire(10)
	return lock
}

func (r *RDLSource) GrantLotteryTimesForUserLock(promotionId, userID int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(grantLotteryTimesForUserLockKey, promotionId, userID))
	lock.SetExpire(10)
	return lock
}

func (r *RDLSource) PromotionParticipateDL(userId, promotionId int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(participationLockKey, userId, promotionId))
	lock.SetExpire(10)
	return lock
}

func (r *RDLSource) CommonLock(lockKey string) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, lockKey)
	lock.SetExpire(10)
	return lock
}

func TryAcquireRDL(ctx context.Context, lock *redis.RedisLock, wait time.Duration) (bool, error) {
	until := time.Now().Add(wait)
	for {
		if time.Now().After(until) {
			return false, nil
		}
		ok, err := lock.AcquireCtx(ctx)
		if err != nil {
			return false, err
		} else if ok {
			return true, nil
		} else {
			time.Sleep(100 * time.Millisecond)
		}
	}
}

package dao

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"time"
)

const (
	autoLotteryKey                  = "cash:promotion:luckyWheel:autoLottery:%d"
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

func (r *RDLSource) DisbursementPrizeDL(promotionId int64, prizeId int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(drawLockKey, promotionId, prizeId))
	lock.SetExpire(10)
	return lock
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

package dao

import (
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	drawLockKey = "cash:promotion:luckyWheel:rdl:user:%d:promotionId%d"
)

type RDLSource struct {
	store *redis.Redis
}

func NewRDLSource(store *redis.Redis) *RDLSource {
	return &RDLSource{store: store}
}

func (r *RDLSource) DrawLuckyWheelDL(userId, promotionId int64) *redis.RedisLock {
	lock := redis.NewRedisLock(r.store, fmt.Sprintf(drawLockKey, userId, promotionId))
	lock.SetExpire(10)
	return lock
}

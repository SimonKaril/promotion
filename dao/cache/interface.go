package cache

import (
	"context"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type DaoManager struct {
	redis.Redis
}

func NewDaoManager(rdsCli redis.Redis) DaoManager {
	return DaoManager{
		rdsCli,
	}
}

func (d *DaoManager) LuckyWheelCache() LuckyWheelCache {
	return newLuckyWheelOperator(d.Redis)
}

type LuckyWheelCache interface {
	Incr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	Decr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	DrawLock(ctx context.Context, promotionId, userId int64) (bool, error)
	DrawUnlock(ctx context.Context, promotionId, userId int64) error
}

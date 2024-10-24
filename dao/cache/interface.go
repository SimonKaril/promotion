package cache

import (
	"context"
	"git.168tzi.com/cash/promotion/types/promotion"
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

func (d *DaoManager) ReportCache() ReportCache {
	return newReportOperator(d.Redis)
}

type LuckyWheelCache interface {
	Incr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	Decr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	DrawLock(ctx context.Context, promotionId, userId int64) (bool, error)
	DrawUnlock(ctx context.Context, promotionId, userId int64) error
}

type ReportCache interface {
	SetUser(ctx context.Context, userInfo *promotion.UserInfoFull) error
	GetUser(ctx context.Context, userId int64) (*promotion.UserInfoFull, error)
	GetUserBetTopUpAmount(ctx context.Context, userId int64, currency, typ string) (string, error)
	SetUserBetTopUpAmount(ctx context.Context, userId int64, amount, currency, typ string) error
}

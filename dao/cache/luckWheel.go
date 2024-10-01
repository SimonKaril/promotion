package cache

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	prizeAmountLimitKey     = "cash:promotion:luckyWheel:%d:%d"
	drawLockKey             = "cash:promotion:luckyWheel:drawLock:%d:%d"
	drawLockExpire      int = 15
)

func getPrizeAmountLimitKey(promotionId, prizeId int64) string {
	return fmt.Sprintf(prizeAmountLimitKey, promotionId, prizeId)
}

func getDrawLockKey(promotionId, userId int64) string {
	return fmt.Sprintf(drawLockKey, promotionId, userId)
}

type luckyWheelOperator struct {
	redis.Redis
}

func newLuckyWheelOperator(rdsCli redis.Redis) *luckyWheelOperator {
	return &luckyWheelOperator{
		rdsCli,
	}
}

func (l *luckyWheelOperator) Incr(ctx context.Context, promotionId, prizeId int64) (int64, error) {
	key := getPrizeAmountLimitKey(promotionId, prizeId)
	return l.Redis.IncrCtx(ctx, key)
}

func (l *luckyWheelOperator) Decr(ctx context.Context, promotionId, prizeId int64) (int64, error) {
	key := getPrizeAmountLimitKey(promotionId, prizeId)
	return l.Redis.DecrCtx(ctx, key)
}

func (l *luckyWheelOperator) DrawLock(ctx context.Context, promotionId, userId int64) (bool, error) {
	key := getDrawLockKey(promotionId, userId)
	return l.Redis.SetnxExCtx(ctx, key, "1", drawLockExpire)
}

func (l *luckyWheelOperator) DrawUnlock(ctx context.Context, promotionId, userId int64) error {
	key := getDrawLockKey(promotionId, userId)
	_, err := l.Redis.DelCtx(ctx, key)
	return err
}

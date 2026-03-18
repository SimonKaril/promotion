package cache

import (
	"context"
	"fmt"
	"strconv"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	prizeAmountLimitKey             = "cash:promotion:luckyWheel:%d:%d"
	drawLockKey                     = "cash:promotion:luckyWheel:drawLock:%d:%d"
	lotteryTimesUserIdsKey          = "cash:promotion:luckyWheel:userIds:%d"
	grantLotteryTimesLockKey        = "cash:promotion:luckyWheel:grantLotteryTimes:%d"
	lotteryTimeGiftUniqueKey        = "cash:promotion:luckyWheel:lotteryTimeGift:%d:%d:%d:%d:%d"
	drawLockExpire              int = 15
	grantLotteryTimesLockExpire int = 5
	existGiftExpire                 = 3600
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

func getLotteryTimesUserIdsKey(promotionId int64) string {
	return fmt.Sprintf(lotteryTimesUserIdsKey, promotionId)
}

func getGrantLotteryTimesLockKey(promotionId int64) string {
	return fmt.Sprintf(grantLotteryTimesLockKey, promotionId)
}

func (l *luckyWheelOperator) CollectUserId(ctx context.Context, promotionId, userId int64, currency string) error {
	return l.CollectUserIds(ctx, promotionId, map[int64]string{userId: currency})
}

func (l *luckyWheelOperator) CollectUserIds(ctx context.Context, promotionId int64, userIdMap map[int64]string) error {
	userIdStringMap := make(map[string]string)
	for k, v := range userIdMap {
		userIdStringMap[fmt.Sprint(k)] = v
	}

	return l.Redis.HmsetCtx(ctx, getLotteryTimesUserIdsKey(promotionId), userIdStringMap)
}

func (l *luckyWheelOperator) GetUserIdsLength(ctx context.Context, promotionId int64) (int, error) {
	return l.Redis.HlenCtx(ctx, getLotteryTimesUserIdsKey(promotionId))
}

func (l *luckyWheelOperator) GetUserIds(ctx context.Context, promotionId int64) (map[int64]string, error) {
	script := redis.NewScript(`
                local data = redis.call('HGETALL', KEYS[1])
                redis.call('DEL', KEYS[1])
                return data
            `)
	rawData, err := l.Redis.ScriptRunCtx(ctx, script, []string{getLotteryTimesUserIdsKey(promotionId)})
	if err != nil {
		return nil, err
	}

	userIds := make(map[int64]string)
	for uId, currency := range rawData.(map[string]string) {
		uID, _ := strconv.ParseInt(uId, 10, 64)
		userIds[uID] = currency
	}

	return userIds, nil
}

func (l *luckyWheelOperator) DeleteUserIds(ctx context.Context, promotionId int64) error {
	_, err := l.Redis.DelCtx(ctx, getLotteryTimesUserIdsKey(promotionId))
	return err
}

func getLotteryTimesGiftUniqueKey(promotionId, userId, conditionId, conditionCurrencyId int64, keyTime int64) string {
	return fmt.Sprintf(lotteryTimeGiftUniqueKey, promotionId, userId, conditionId, conditionCurrencyId, keyTime)
}

func (l *luckyWheelOperator) SetLotteryTimesGiftUniqueKey(ctx context.Context, promotionId, userId, conditionId, conditionCurrencyId int64, keyTime int64) error {
	return l.Redis.SetexCtx(ctx, getLotteryTimesGiftUniqueKey(promotionId, userId, conditionId, conditionCurrencyId, keyTime), "1", existGiftExpire)
}

func (l *luckyWheelOperator) ExistLotteryTimesGiftUniqueKey(ctx context.Context, promotionId, userId, conditionId, conditionCurrencyId int64, keyTime int64) (bool, error) {
	return l.Redis.ExistsCtx(ctx, getLotteryTimesGiftUniqueKey(promotionId, userId, conditionId, conditionCurrencyId, keyTime))
}

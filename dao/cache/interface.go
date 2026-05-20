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

func (d *DaoManager) InviteCache() InviteCache {
	return newInviteOperator(d.Redis)
}

type LuckyWheelCache interface {
	Incr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	Decr(ctx context.Context, promotionId, prizeId int64) (int64, error)
	DrawLock(ctx context.Context, promotionId, userId int64) (bool, error)
	DrawUnlock(ctx context.Context, promotionId, userId int64) error
	CollectUserId(ctx context.Context, promotionId, userId int64, currency string) error
	CollectUserIds(ctx context.Context, promotionId int64, userIdMap map[int64]string) error
	GetUserIdsLength(ctx context.Context, promotionId int64) (int, error)
	GetUserIds(ctx context.Context, promotionId int64) (map[int64]string, error)
	DeleteUserIds(ctx context.Context, promotionId int64) error

	SetLotteryTimesGiftUniqueKey(ctx context.Context, promotionId, userId, conditionId, conditionCurrencyId int64, keyTime int64) error
	ExistLotteryTimesGiftUniqueKey(ctx context.Context, promotionId, userId, conditionId, conditionCurrencyId int64, keyTime int64) (bool, error)
}

type ReportCache interface {
	SetUser(ctx context.Context, userInfo *promotion.UserInfoFull) error
	GetUser(ctx context.Context, userId int64) (*promotion.UserInfoFull, error)
	GetUserBetTopUpAmount(ctx context.Context, userId int64, currency, typ string) (string, error)
	SetUserBetTopUpAmount(ctx context.Context, userId int64, amount, currency, typ string) error
}

type InviteCache interface {
	// CollectUserId 入队 + 返回写入后的队列大小，subscriber 据此决定是否早触发 scheduler。
	CollectUserId(ctx context.Context, userId int64) (int64, error)
	// PopUserIds 原子地取出最多 max 个 userId；max<=0 表示取出全部（兜底语义）。
	PopUserIds(ctx context.Context, max int) ([]int64, error)
	ReAddUserIds(ctx context.Context, userIds []int64) error
}

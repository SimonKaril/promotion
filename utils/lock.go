package utils

import (
	"context"
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"time"
)

type Handler interface {
	GetSvcCtx() *svc.ServiceContext
}

// AcquireLockIfNeeded 主动参与的活动则获取锁
func AcquireLockIfNeeded(h Handler, ctx context.Context, promo *model.Promotion, userId int64) (*redis.RedisLock, error) {

	if promo.Join != promotion.PromotionJoinType_PromotionJoinTypeManual {
		return nil, nil
	}

	lock := h.GetSvcCtx().RDLSource.PromotionParticipateDL(userId, promo.Id)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion PromotionParticipateDL err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire PromotionParticipateDL failed")
	}

	return lock, nil
}

func Unlock(ctx context.Context, lock *redis.RedisLock) {
	if lock != nil {
		_, err := lock.ReleaseCtx(context.WithoutCancel(ctx))
		logx.WithContext(ctx).Errorf("PromotionParticipateDL release err: %+v", err)
	}
}

// AcquireLockIfNeeded 主动参与的活动则获取锁
func AcquireLockForGrantLuckyLotteryTimes(h Handler, ctx context.Context, promotionId int64) (*redis.RedisLock, error) {
	lock := h.GetSvcCtx().RDLSource.GrantLotteryTimesLock(promotionId)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion GrantLotteryTimesLock err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire GrantLotteryTimesLock failed")
	}

	return lock, nil
}

// 給用戶发抽奖次数时需要锁住用户
func AcquireLockUserForGrantLuckyLotteryTimes(h Handler, ctx context.Context, promotionId, userId int64) (*redis.RedisLock, error) {
	lock := h.GetSvcCtx().RDLSource.GrantLotteryTimesForUserLock(promotionId, userId)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion GrantLotteryTimesLock err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire GrantLotteryTimesLock failed")
	}

	return lock, nil
}

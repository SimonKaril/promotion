package utils

import (
	"context"
	
	"git.168tzi.com/cash/common/cashlog"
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
		cashlog.WithContext(ctx).SysWarnf("PromotionParticipateDL release err: %+v", err)
	}
}

func CommonLock(h Handler, ctx context.Context, lockKey string) (*redis.RedisLock, error) {
	lock := h.GetSvcCtx().RDLSource.CommonLock(lockKey)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion CommonLock err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire CommonLock failed")
	}

	return lock, nil
}

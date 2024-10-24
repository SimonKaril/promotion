package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ReportOperator struct {
	redis.Redis
}

func newReportOperator(rdsCli redis.Redis) *ReportOperator {
	return &ReportOperator{
		rdsCli,
	}
}

func getUserCacheKey(userId int64) string {
	return fmt.Sprintf("invitation-report-user:%d", userId)
}

func getUserBetTopUpKey(typ, currency string, userId int64) string {
	return fmt.Sprintf("invitation-report-%s:%d:%s", typ, userId, currency)
}

func (r *ReportOperator) SetUser(ctx context.Context, userInfo *promotion.UserInfoFull) error {
	bytes, err := json.Marshal(userInfo)
	if err != nil {
		return err
	}
	err = r.Redis.SetexCtx(ctx, getUserCacheKey(userInfo.User.Id), string(bytes), 3000)
	if err != nil {
		return err
	}

	return nil
}

func (r *ReportOperator) GetUser(ctx context.Context, userId int64) (*promotion.UserInfoFull, error) {
	userInfoString, err := r.Redis.GetCtx(ctx, getUserCacheKey(userId))
	if err != nil {
		return nil, err
	}

	if userInfoString == "" {
		return nil, nil
	}

	var userInfo promotion.UserInfoFull
	err = json.Unmarshal([]byte(userInfoString), &userInfo)
	if err != nil {
		return nil, err
	}

	return &userInfo, nil
}

func (r *ReportOperator) GetUserBetTopUpAmount(ctx context.Context, userId int64, currency, typ string) (string, error) {
	amountStr, err := r.Redis.GetCtx(ctx, getUserBetTopUpKey(typ, currency, userId))
	if err != nil {
		return "", err
	}

	return amountStr, nil
}

func (r *ReportOperator) SetUserBetTopUpAmount(ctx context.Context, userId int64, amount, currency, typ string) error {
	err := r.Redis.SetexCtx(ctx, getUserBetTopUpKey(typ, currency, userId), amount, 10) //10s缓存 高并发优化
	if err != nil {
		return err
	}

	return nil
}

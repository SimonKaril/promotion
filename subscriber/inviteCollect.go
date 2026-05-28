package subscriber

import (
	"context"
	"strconv"
	"sync"
	"time"

	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
)

const activeInvitePromotionsCacheTTL = 30 * time.Second

type activeInvitePromotionsCache struct {
	mu        sync.RWMutex
	proms     []model.InvitePromotion
	expiresAt time.Time
}

const inviteeStatsCacheTTL = 60 * time.Second
const inviteeStatsCacheLimit = 100000

func (p *MQSubHandler) collectInviteUserIdIfEligible(ctx context.Context, userId int64) (int64, error) {
	if userId == 0 {
		return 0, nil
	}

	proms := p.fetchActiveInvitePromotions(ctx)
	if len(proms) == 0 {
		return 0, nil
	}

	stats, err := p.getInviteeStats(ctx, userId)
	if err != nil {
		logx.WithContext(ctx).Errorf("collectInviteUserIdIfEligible List UserInvitationStat userId(%d) err(%+v)", userId, err)
		return 0, err
	}
	if len(stats) == 0 {
		return 0, nil
	}

	if !inviteeStatMatchesAnyPromotion(stats, proms) {
		return 0, nil
	}

	return p.svcCtx.Cache.InviteCache().CollectUserId(ctx, userId)
}

func (p *MQSubHandler) fetchActiveInvitePromotions(ctx context.Context) []model.InvitePromotion {
	p.activeInvitePromoCh.mu.RLock()
	if time.Now().Before(p.activeInvitePromoCh.expiresAt) {
		proms := p.activeInvitePromoCh.proms
		p.activeInvitePromoCh.mu.RUnlock()
		return proms
	}
	p.activeInvitePromoCh.mu.RUnlock()

	p.activeInvitePromoCh.mu.Lock()
	defer p.activeInvitePromoCh.mu.Unlock()
	if time.Now().Before(p.activeInvitePromoCh.expiresAt) {
		return p.activeInvitePromoCh.proms
	}

	start, end := time.Now().Add(-time.Hour*24), time.Now()
	proms, _, err := p.svcCtx.Dao.UserInvitePromotionDao().List(ctx, db.PromotionFilterScope(
		db.PromotionEventOverlapScope(start.UnixMilli(), end.UnixMilli()),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
		db.DisabledScope(false),
	))
	if err != nil {
		logx.WithContext(ctx).Errorf("collectInviteUserIdIfEligible fetchActiveInvitePromotions err(%+v)", err)
		return p.activeInvitePromoCh.proms
	}
	p.activeInvitePromoCh.proms = proms
	p.activeInvitePromoCh.expiresAt = time.Now().Add(activeInvitePromotionsCacheTTL)
	return proms
}

func (p *MQSubHandler) getInviteeStats(ctx context.Context, userId int64) ([]model.UserInvitationStat, error) {
	key := strconv.FormatInt(userId, 10)
	val, err := p.inviteeStatsCh.Take(key, func() (any, error) {
		stats, _, dbErr := p.svcCtx.Dao.UserInvitationStatsDao().List(ctx, db.InviteStatInvitee(userId))
		if dbErr != nil {
			return nil, dbErr
		}
		return stats, nil
	})
	if err != nil {
		return nil, err
	}
	if val == nil {
		return nil, nil
	}
	stats, ok := val.([]model.UserInvitationStat)
	if !ok {
		return nil, nil
	}
	return stats, nil
}

func inviteeStatMatchesAnyPromotion(stats []model.UserInvitationStat, proms []model.InvitePromotion) bool {
	for _, stat := range stats {
		for _, prom := range proms {
			if prom.Promotion.CompanyId != stat.CompanyId {
				continue
			}
			if stat.InviteeDisbursed && stat.Disbursed {
				continue
			}
			if stat.InviteeRegisterTime >= prom.Promotion.EventStart && stat.InviteeRegisterTime <= prom.Promotion.EventEnd {
				return true
			}
		}
	}
	return false
}

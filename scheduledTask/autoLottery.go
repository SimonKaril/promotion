package scheduledTask

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type luckyWheelPromotion struct {
	svcCtx *svc.ServiceContext
}

func (l *luckyWheelPromotion) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	logx.WithContext(ctx).Infof("luckyWheelPromotion run at %v", time.Now().String())
	proms := l.listLatestLuckyWheelPromotion(ctx)
	companyIds := make([]int64, 0, len(proms))
	for _, p := range proms {
		companyIds = append(companyIds, p.Promotion.CompanyId)
	}
	companyIds = utils.UniqueSlice(companyIds)
	userResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListUserWithExtra(ctx, &users.ListUserWithExtraRequest{UserId: companyIds})
	if err != nil || userResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId err: %v", err)
		return
	}
	companyTimezone := make(map[int64]string)
	for _, user := range userResp.UserList {
		if user.User == nil || user.CompanyExtra == nil {
			logx.WithContext(ctx).Errorf("user.User nil: %+v", user)
			continue
		}
		companyTimezone[user.User.CompanyId] = user.CompanyExtra.Timezone
	}

	for _, p := range proms {
		if len(p.LuckyWheelPrizeList) == 0 {
			continue
		}
		l.resetPrizeAwardedTimes(ctx, &p, companyTimezone[p.Promotion.CompanyId])

		if !p.Promotion.AutoLottery {
			continue
		}
		// 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间，如果活动被删除了则不适用此规则
		if p.DeleteTime == 0 && ((p.Extra.Data().DrawEndTime > 0 && p.Extra.Data().DrawEndTime >= time.Now().UnixMilli()) ||
			p.Promotion.EventEnd >= time.Now().UnixMilli()) {
			continue
		}
		data, err := l.svcCtx.Dao.UserMetaDataDao().GetLatestByKey(ctx, isAutoLotteryKey(p.Promotion.CompanyId, p.PromotionId))
		if err != nil {
			logx.WithContext(ctx).Infof("luckyWheelPromotion GetLatestByKey.Err: %v", err)
			continue
		}

		if data.Id != 0 { //已经执行过自动抽奖的活动
			continue
		}

		logic.NewAutoLottery(l.svcCtx).Execute(ctx, &p, companyTimezone[p.Promotion.CompanyId])
	}
}

func isAutoLotteryKey(companyId, promId int64) string {
	return fmt.Sprintf("%d:%d:isAutoLottery", promId, companyId)
}

func (l *luckyWheelPromotion) resetPrizeAwardedTimes(ctx context.Context, promotion *model.LuckyWheelPromotion, timezone string) {
	now := time.Now().In(time.FixedZone(timezone, 0))
	for _, prize := range promotion.LuckyWheelPrizeList {
		switch prize.AwardedResetPeriod {
		case 0:
			continue
		case 1:
			if !(prize.LastResetTime.Day() != now.Day()) {
				continue
			}
		case 7:
			year, week := prize.LastResetTime.ISOWeek()
			nowYear, nowWeek := now.ISOWeek()
			if !(year != nowYear || week != nowWeek) {
				continue
			}
		case 30:
			if !(prize.LastResetTime.Month() != now.Month() || prize.LastResetTime.Year() != now.Year()) {
				continue
			}
		default:
			logx.Errorf("invalid awarded reset period: %+v", prize)
			continue
		}
		err := l.svcCtx.Dao.LuckWheelPrizeDao().ResetPrizeAwardedTimes(ctx, prize.Id, now)
		if err != nil {
			logx.Errorf("ResetPrizeAwardedTimes err: %+v", err)
		} else {
			logx.Infof("ResetPrizeAwardedTimes success: %+v", prize)
		}
	}
}

func (l *luckyWheelPromotion) listLatestLuckyWheelPromotion(ctx context.Context) []model.LuckyWheelPromotion {
	promotions, err := l.svcCtx.Dao.PromotionDao().GroupByCompanyId(ctx,
		db.UnScoped(),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.EventStartTimeBeforeScope(time.Now().UnixMilli()),
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil
	}

	promotionIds := make([]int64, 0, len(promotions))
	for _, prom := range promotions {
		promotionIds = append(promotionIds, prom.Id)
	}

	luckyWheelPromotions, err := l.svcCtx.Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds, db.UnScoped())
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil
	}

	return luckyWheelPromotions
}

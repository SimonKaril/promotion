package scheduledTask

import (
	"context"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/promEnum"
	"strconv"
	"strings"
	"time"

	"fmt"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	pageSizeLimit        = 100000
	concurrentWorkerSize = 100
	maxRetryTimes        = 3
	maxExecuteTime       = 30 * time.Minute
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
	companyIdToLatestPromId := l.listLatestCompanyPromotionId(ctx, &companyIds)
	logx.WithContext(ctx).Infof("luckyWheelPromotion run companyIdToLatestPromId: %v", companyIdToLatestPromId)
	for _, p := range proms {
		if len(p.LuckyWheelPrizeList) == 0 {
			continue
		}
		l.resetPrizeAwardedTimes(ctx, &p, companyTimezone[p.Promotion.CompanyId])
		// 兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间
		if (p.Extra.Data().DrawEndTime > 0 && p.Extra.Data().DrawEndTime >= time.Now().UnixMilli()) ||
			p.Promotion.EventEnd >= time.Now().UnixMilli() {
			continue
		}

		if !p.Promotion.AutoLottery {
			continue
		}

		if id, ok := companyIdToLatestPromId[p.Promotion.CompanyId]; ok && p.PromotionId < id {
			continue
		}

		logic.NewAutoLottery(l.svcCtx).Execute(ctx, &p, companyTimezone[p.Promotion.CompanyId])
	}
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

func getCompanyLatestPromIdKey(companyId int64) string {
	return fmt.Sprintf("luckywheel:CompanyProm:%d", companyId)
}

func (l *luckyWheelPromotion) listLatestCompanyPromotionId(ctx context.Context, companyIds *[]int64) map[int64]int64 {
	keys := make([]string, 0, len(*companyIds))
	for _, id := range *companyIds {
		keys = append(keys, getCompanyLatestPromIdKey(id))
	}
	data, err := l.svcCtx.Dao.UserMetaDataDao().ListByKeys(ctx, keys)
	if err != nil {
		logx.WithContext(ctx).Errorf("userMetaDataDao.ListByKeys err: %v", err)
		return nil
	}

	m := make(map[int64]int64)
	for _, d := range data {
		promId, _ := strconv.ParseInt(d.Value, 10, 64)
		splits := strings.Split(d.Key, ":")
		companyIdStr := splits[len(splits)-1]
		companyId, _ := strconv.ParseInt(companyIdStr, 10, 64)
		m[companyId] = promId
	}

	return m
}

func (l *luckyWheelPromotion) listLatestLuckyWheelPromotion(ctx context.Context) []model.LuckyWheelPromotion {
	//先找到最近三小时内结束的所有转盘活动，因为1小时执行一次的原因有3次容错机会
	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(ctx,
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.EventEndNearThreeHour(time.Now().UnixMilli()),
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

	luckyWheelPromotions, err := l.svcCtx.Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil
	}

	return luckyWheelPromotions
}

func (l *luckyWheelPromotion) preHandleUserSpinTimesRecords(ctx context.Context, promotionId int64, recordChan chan<- *model.UserSpinTimesRecord, currencyToPrizes map[string][]*model.LuckyWheelPrize) (int64, error) {

	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(ctx, &model.UserSpinTimesRecord{PromotionId: promotionId}, db.Where("residue_times > ?", 0), db.Groups("user_id"))
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.CountByModel err: %v", err)
		return 0, err
	}
	if count <= 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecordDao.CountByModel count: %v, auto lottery finished", count)
		return count, nil
	}

	go func() {
		defer close(recordChan)
		// 这里目的要先判断是否已经没有奖了，没有奖了就把所有用户剩余次数清空
		currencyToNoPrize := make(map[string]bool)
		for _, prizes := range currencyToPrizes {
			currencyToNoPrize[prizes[0].Currency] = instrument.IsPrizeOrTimesAllLimited(prizes)
		}
		var i int64
		for i = 0; i < count; i += pageSizeLimit {
			size := count - i
			if size > pageSizeLimit {
				size = pageSizeLimit
			}
			userSpinTimesRecords, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListUserIds(ctx, promotionId, int(size), int(i*pageSizeLimit))
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.PageListUserIds err: %v", err)
				return
			}

			updateRecords := make([]*model.UserSpinTimesRecord, 0, len(userSpinTimesRecords))
			for _, userSpinTimesRecord := range userSpinTimesRecords {
				u := userSpinTimesRecord
				if currencyToNoPrize[u.Currency] {
					u.ResidueTimes = 0
					updateRecords = append(updateRecords, u)
					continue
				}

				recordChan <- u
			}

			if len(updateRecords) == 0 {
				continue
			}

			err = l.svcCtx.Dao.UserSpinTimesRecordDao().Save(ctx, updateRecords...)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserSpinTimesRecordDao.Save err: %v", err)
				continue
			}
		}
	}()

	return count, nil
}

func (l *luckyWheelPromotion) CheckUserTriggerAwardLimited(ctx context.Context, userId int64, currency, timezone string, prom *model.LuckyWheelPromotion) (limited int, err error) {
	data := model.LuckyWheelConditionExtra{}
	for _, con := range prom.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == currency {
			data = d
			break
		}
	}
	//检查是否开启限制中奖
	if !data.LimitedAward {
		return
	}

	var permitted bool
	if data.DailyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 1, nil)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.DailyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardDaily
			return
		}
	}

	if data.WeeklyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 7, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.WeeklyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardWeekly
			return
		}
	}

	if data.MonthlyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfDaysByTimezone(timezone, 30, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, prom.PromotionId, currency, start, end, data.MonthlyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardMonthly
			return
		}
	}

	return
}

func (l *luckyWheelPromotion) isDrawPermittedByLimitAward(ctx context.Context, userId, promotionId int64, currency string, start, end int64, limit int32) (bool, error) {
	where := model.UserSpinTimesRecord{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	}
	spinsTimes, err := l.svcCtx.Dao.UserSpinTimesRecordDao().SumUsedTimesByModel(ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		logx.WithContext(ctx).Errorf("get user spins today failed, err: %v", err)
		return false, err
	}

	if int32(spinsTimes) < limit {
		return false, nil
	}

	return true, nil
}

func (l *luckyWheelPromotion) recordLog(ctx context.Context, record *model.UserSpinTimesRecord, companyId int64, oriTimes int32) error {
	//记录日志, todo: 414版本暂不记录
	//_ = instrument.RecordOperationLog(ctx, l.svcCtx, instrument.RecordLogContext{
	//	Origin:        map[string]interface{}{},
	//	Updated:       map[string]interface{}{},
	//	Action:        opsLog.ActionType_UPDATE,
	//	FirstModule:   opsLog.FirstModule_OPERATION,
	//	SecondModule:  "会员",
	//	ActionContent: "系统自动抽奖",
	//	RpcApi:        "promotion.AutoLottery",
	//	TargetUserId:  companyId,
	//})

	details := make([]*model.UserSpinTimesRecordDetail, 0, 2)
	details = append(details, &model.UserSpinTimesRecordDetail{
		UserId:        record.UserId,
		PromotionId:   record.PromotionId,
		Currency:      record.Currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery),
		Times:         oriTimes - record.ResidueTimes,
	})
	if record.ResidueTimes > 0 {
		details = append(details, &model.UserSpinTimesRecordDetail{
			UserId:        record.UserId,
			PromotionId:   record.PromotionId,
			Currency:      record.Currency,
			OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset),
			Times:         record.ResidueTimes,
		})
		record.ResidueTimes = 0
	}

	recordDao := l.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := l.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err := l.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err := detailRecordDao.Save(ctx, details...)
			if err != nil {
				return err
			}
			return nil
		},
		func() error {
			err := recordDao.Save(ctx, record)
			if err != nil {
				return err
			}
			return nil
		},
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("AutoLottery save user recordLog failed, err: %v", err)
		return err
	}

	return nil
}

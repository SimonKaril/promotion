package workflows

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	pUtils "git.168tzi.com/cash/promotion/utils"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

func GetAvailableLuckyWheelPromotionActivity(ctx context.Context, traceId string, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	traceCtx := logx.ContextWithFields(context.Background(), logx.LogField{Key: "trace", Value: traceId})

	promotions, _, err := svcCtx.Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(traceCtx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		logx.WithContext(traceCtx).Infof("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotions[0].Id)
	if err != nil {
		logx.WithContext(traceCtx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

func GetUserJoinedRecord(ctx context.Context, userId int64, prom *model.Promotion) (*model.UserJoinRecord, error) {
	//查找用户是否主动参与了活动
	record, err := svcCtx.Dao.UserJoinRecordDao().Get(ctx, userId, db.PromotionIdScope(prom.Id))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return record, nil
}

type UserAmountFlowContext struct {
	UserId                       int64
	PromotionId                  int64
	Currency                     string
	WalletTotalRequireAmountFlow string
	WalletTotalAmountFlow        string
}

func GetUserWithdrawFlowActivity(ctx context.Context, data UserAmountFlowContext) (*model.UserAmountFlow, error) {
	userAmountFlow, err := svcCtx.Dao.UserAmountFlowDao().GetByModel(ctx, &model.UserAmountFlow{
		UserId:      data.UserId,
		PromotionId: data.PromotionId,
		Currency:    data.Currency,
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	walletTotalRequireAmountFlow, _ := decimal.NewFromString(data.WalletTotalRequireAmountFlow)
	walletTotalAmountFlow, _ := decimal.NewFromString(data.WalletTotalAmountFlow)
	if userAmountFlow.Id == 0 {
		userAmountFlow.UserId = data.UserId
		userAmountFlow.PromotionId = data.PromotionId
		userAmountFlow.Currency = data.Currency
		userAmountFlow.WithdrawAmountFlow = walletTotalRequireAmountFlow.Sub(walletTotalAmountFlow)
		err = svcCtx.Dao.UserAmountFlowDao().Save(ctx, userAmountFlow)
		if err != nil && !utils.IsDuplicateKeyError(err) {
			return nil, err
		}
	}

	return userAmountFlow, nil
}

type ProcessLuckyWheelActivityContext struct {
	UserId          int64
	DepositAmount   decimal.Decimal
	TotalAmountFlow decimal.Decimal
	UserAmountFlow  *model.UserAmountFlow
	Prom            *model.LuckyWheelPromotion
	Timezone        string
	TraceId         string
	NaturalPeriod   int32
	KeyTime         int64
}

func ProcessLuckyWheelPromotionActivity(ctx context.Context, data ProcessLuckyWheelActivityContext) (string, error) {
	traceCtx := GetTraceCtxFromTraceId(data.TraceId)

	data.TotalAmountFlow = data.TotalAmountFlow.Add(data.UserAmountFlow.WithdrawAmountFlow)
	redisLock, err := AcquireLockUserForGrantLuckyLotteryTimes(traceCtx, data.Prom.PromotionId, data.UserId)
	if err != nil {
		logx.WithContext(traceCtx).Errorf("try to get promotion:%d, AcquireLockForGrantLuckyLotteryTimes error(%v)", data.Prom.PromotionId, err)
		return "", err
	}
	defer pUtils.Unlock(traceCtx, redisLock)

	currencyToCondCurrencies := getLuckyWheelCurrencyConditions(data.Prom)
	condCurrencies, ok := currencyToCondCurrencies[data.UserAmountFlow.Currency]
	if !ok {
		return fmt.Sprintf("can't find condCurrency for user: %d, promotion: %d, currency: %s", data.UserAmountFlow.UserId, data.UserAmountFlow.PromotionId, data.UserAmountFlow.Currency), nil
	}

	meetCondCurrencies, err := getMeetLuckyWheelCondCurrencies(traceCtx, data.DepositAmount, data.TotalAmountFlow, data.UserAmountFlow, data.Prom, condCurrencies, data.KeyTime, data.NaturalPeriod, data.Timezone)
	if err != nil {
		return "", err
	}

	if len(meetCondCurrencies) == 0 {
		return fmt.Sprintf("UserSpinTimesRecord: no condition currencies, userId: %d, promotion: %d", data.UserAmountFlow.UserId, data.UserAmountFlow.PromotionId), nil
	}

	err = updateUserSpinTimesRecord(traceCtx, data.Prom.PromotionId, data.UserId, meetCondCurrencies, data.Timezone, data.KeyTime)
	if err != nil {
		return "", err
	}

	return "", nil
}

func getLuckyWheelCurrencyConditions(prom *model.LuckyWheelPromotion) map[string][]*model.LuckyWheelConditionCurrency {
	result := make(map[string][]*model.LuckyWheelConditionCurrency)
	for _, cond := range prom.LuckyWheelConditionList {
		for _, condCurrency := range cond.CurrencyAmountInfo {
			condCurrency := condCurrency
			if _, ok := result[condCurrency.Currency]; !ok {
				result[condCurrency.Currency] = make([]*model.LuckyWheelConditionCurrency, 0, len(cond.CurrencyAmountInfo))
			}

			result[condCurrency.Currency] = append(result[condCurrency.Currency], &condCurrency)
		}
	}

	return result
}

func getMeetLuckyWheelCondCurrencies(ctx context.Context, depositAmount, totalAmountFlow decimal.Decimal, userAmountFlow *model.UserAmountFlow, prom *model.LuckyWheelPromotion, condCurrencies []*model.LuckyWheelConditionCurrency, keyTime int64, naturalPeriod int32, timezone string) ([]*model.LuckyWheelConditionCurrency, error) {

	passCondCurrencies := make([]*model.LuckyWheelConditionCurrency, 0)
	for _, condCurrency := range condCurrencies {
		logx.WithContext(ctx).Infof("condCurrency: %+v, depositAmount: %s, totalAmountFlow: %s", *condCurrency, depositAmount.String(), totalAmountFlow.String())
		//检查 累计充值要求
		if condCurrency.TotalAmountRequire.GreaterThan(depositAmount) {
			continue
		}
		// 检查 流水要求
		if condCurrency.TotalFlowAmountRequire.GreaterThan(totalAmountFlow) {
			continue
		}

		//不需要检查 提款流水要求，在外层已检查过
		//还要检查是否detailRecord已经发放过该奖励了，如果发放过就不在发放, 查詢的次數太多，加入到redis中
		exist, err := svcCtx.Cache.LuckyWheelCache().ExistLotteryTimesGiftUniqueKey(ctx, prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id, keyTime)
		if err == nil && exist {
			logx.WithContext(ctx).Infof("ExistLotteryTimesGiftUniqueKey: %d %d %d %d", prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
			continue
		}

		var lastTime int64 = 0
		lastDetailRecord, err := svcCtx.Dao.UserSpinTimesRecordDetailDao().GetLast(ctx, &model.UserSpinTimesRecordDetail{
			UserId:              userAmountFlow.UserId,
			PromotionId:         prom.PromotionId,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.GetLast failed:%v", err)
			return nil, err
		}
		if err == nil {
			lastTime = lastDetailRecord.CreateTime
		}

		if !validateLastTime(lastTime, naturalPeriod, timezone) {
			cond := condCurrency
			passCondCurrencies = append(passCondCurrencies, cond)
		}
	}

	return passCondCurrencies, nil
}

func updateUserSpinTimesRecord(ctx context.Context, promotionId, userId int64, condCurrencies []*model.LuckyWheelConditionCurrency, timezone string, keyTime int64) error {

	currency := condCurrencies[0].Currency
	//检查是否今日已有 user_spin_times_record, 没有则创建, 有就更新
	record, err := svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(ctx, nil, userId, promotionId, currency, timezone)
	if err != nil {
		return err
	}

	createRecordDetails := make([]*model.UserSpinTimesRecordDetail, 0, len(condCurrencies))
	var giftTimes int32
	for _, condCurrency := range condCurrencies {
		giftTimes += int32(condCurrency.PromotionStable.IntPart())
		m := model.UserSpinTimesRecordDetail{
			UserId:              userId,
			PromotionId:         promotionId,
			Currency:            currency,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
			Times:               int32(condCurrency.PromotionStable.IntPart()),
			OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem),
		}
		createRecordDetails = append(createRecordDetails, &m)
	}
	logx.WithContext(ctx).Infof("userId: %d in promotion: %d get %d(%d) lottery times", userId, promotionId, giftTimes, record.ResidueTimes)
	record.SystemGiftTimes += giftTimes
	record.ResidueTimes += giftTimes
	//更新數據庫
	recordDao := svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			err = recordDao.Save(ctx, record)
			if err != nil {
				logx.WithContext(ctx).Errorf("recordDao.Save(updateRecords...) error:%v", err)
				return err
			}
			return nil
		},
		func(ctx context.Context) error {
			err = detailRecordDao.Create(ctx, createRecordDetails...)
			if err != nil {
				logx.WithContext(ctx).Errorf("detailRecordDao.Create(createRecordDetails...) error:%v", err)
				return err
			}
			for _, record := range createRecordDetails {
				err = svcCtx.Cache.LuckyWheelCache().SetLotteryTimesGiftUniqueKey(ctx, record.PromotionId, record.UserId, record.ConditionId, record.ConditionCurrencyId, keyTime)
				if err != nil {
					logx.WithContext(ctx).Errorf("LuckyWheelCache.SetLotteryTimesGiftUniqueKey failed:%v", err)
					return err
				}
			}

			return nil
		},
	})
	if err != nil {
		return err
	}

	return nil
}

func AcquireLockUserForGrantLuckyLotteryTimes(ctx context.Context, promotionId, userId int64) (*redis.RedisLock, error) {
	lock := svcCtx.RDLSource.GrantLotteryTimesForUserLock(promotionId, userId)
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

func determineStartTimeOfLifeCycle(createTime int64, naturalPeriod int32, timezone string) (int64, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	convertedTime := time.UnixMilli(createTime).In(loc)
	switch naturalPeriod {
	case 0:
		return 0, errors.New("naturalPeriod is 0")
	case 1:
		startTime := time.Date(convertedTime.Year(), convertedTime.Month(), convertedTime.Day(), 0, 0, 0, 0, loc).UnixMilli()
		return startTime, nil

	case 7:
		weekday := convertedTime.Weekday()
		offset := (weekday - time.Monday + 7) % 7
		startOfWeek := convertedTime.AddDate(0, 0, -int(offset))
		startTime := time.Date(startOfWeek.Year(), startOfWeek.Month(), startOfWeek.Day(), 0, 0, 0, 0, loc).UnixMilli()
		return startTime, nil

	case 30:
		startTime := time.Date(convertedTime.Year(), convertedTime.Month(), 1, 0, 0, 0, 0, loc).UnixMilli()
		return startTime, nil

	default:
		return 0, errors.New("invalid naturalPeriod: " + strconv.Itoa(int(naturalPeriod)))
	}
}

func getNaturalPeriod(prom *model.LuckyWheelPromotion, currency string) (int32, error) {
	var naturalPeriod int32 = 0
	for _, prize := range prom.LuckyWheelPrizeList {
		if prize.Currency == currency && prize.AwardedResetPeriod > naturalPeriod {
			naturalPeriod = prize.AwardedResetPeriod
		}
	}
	if naturalPeriod == 0 {
		return 0, errors.New("can't find naturalPeriod for currency: " + currency)
	}
	return naturalPeriod, nil
}

func validateLastTime(lastTime int64, naturalPeriod int32, timezone string) bool {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	baseTime := time.UnixMilli(lastTime).In(loc)
	currentTime := time.Now().In(loc)

	switch naturalPeriod {
	case 0:
		return true
	case 1:
		return baseTime.Year() == currentTime.Year() && baseTime.Month() == currentTime.Month() && baseTime.Day() == currentTime.Day()
	case 7:
		lastEventYear, lastEventWeek := baseTime.ISOWeek()
		nowYear, nowWeek := currentTime.ISOWeek()
		return lastEventYear == nowYear && lastEventWeek == nowWeek
	case 30:
		return baseTime.Year() == currentTime.Year() && baseTime.Month() == currentTime.Month()
	}
	return true
}

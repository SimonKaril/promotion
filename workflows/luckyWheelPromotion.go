package workflows

import (
	"context"
	"errors"
	"fmt"
	"git.168tzi.com/cash/common/protocol/users"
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
	"time"
)

func GetAvailableLuckyWheelPromotionActivity(ctx context.Context, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	promotions, _, err := svcCtx.Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Infof("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotions[0].Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

func GetUserJoinPromotionStartTimeActivity(ctx context.Context, user *users.User, prom *model.Promotion) (int64, error) {
	if user.CreateTime > prom.MemberCreateEnd || user.CreateTime < prom.MemberCreateStart {
		logx.WithContext(ctx).Infof("user: %d is not suitable for prom: %d", user.Id, prom.Id)
		return 0, fmt.Errorf("user: %d is not suitable for prom: %d", user.Id, prom.Id)
	}

	if prom.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		//查找用户是否主动参与了活动
		record, err := svcCtx.Dao.UserJoinRecordDao().Get(ctx, user.Id, db.PromotionIdScope(prom.Id))
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, err
		}
		if record.QuitTime != 0 || record.CompleteTime != 0 {
			logx.WithContext(ctx).Infof("user:%d is not joined this promotion, quit:%d, complete:%d", user.Id, record.QuitTime, record.CompleteTime)
			return 0, fmt.Errorf("user:%d is not joined this promotion, quit:%d, complete:%d", user.Id, record.QuitTime, record.CompleteTime)
		}

		return record.JoinTime, nil
	}

	if user.CreateTime > prom.EventStart {
		return user.CreateTime, nil
	}

	return prom.EventStart, nil
}

type UserAmountFlowContext struct {
	UserId                       int64
	PromotionId                  int64
	StartTime                    int64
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
}

func ProcessLuckyWheelPromotionActivity(ctx context.Context, data ProcessLuckyWheelActivityContext) error {
	data.TotalAmountFlow = data.TotalAmountFlow.Add(data.UserAmountFlow.WithdrawAmountFlow)
	redisLock, err := AcquireLockUserForGrantLuckyLotteryTimes(ctx, data.Prom.PromotionId, data.UserId)
	if err != nil {
		logx.WithContext(ctx).Errorf("try to get promotion:%d, AcquireLockForGrantLuckyLotteryTimes error(%v)", data.Prom.PromotionId, err)
		return err
	}
	defer pUtils.Unlock(ctx, redisLock)

	condCurrencies, err := getMeetLuckyWheelCondCurrencies(ctx, data.DepositAmount, data.TotalAmountFlow, data.UserAmountFlow, data.Prom)
	if err != nil {
		return err
	}
	err = updateUserSpinTimesRecord(ctx, data.Prom.PromotionId, data.UserId, condCurrencies, data.Timezone)
	if err != nil {
		return err
	}

	return nil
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

func getMeetLuckyWheelCondCurrencies(ctx context.Context, depositAmount, totalAmountFlow decimal.Decimal, userAmountFlow *model.UserAmountFlow, prom *model.LuckyWheelPromotion) ([]*model.LuckyWheelConditionCurrency, error) {

	currencyToCondCurrencies := getLuckyWheelCurrencyConditions(prom)
	condCurrencies, ok := currencyToCondCurrencies[userAmountFlow.Currency]
	if !ok {
		logx.WithContext(ctx).Infof("can't find condCurrency for user: %d, promotion: %d, currency: %s", userAmountFlow.UserId, userAmountFlow.PromotionId, userAmountFlow.Currency)
		return nil, nil
	}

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
		exist, err := svcCtx.Cache.LuckyWheelCache().ExistLotteryTimesGiftUniqueKey(ctx, prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
		if err == nil && exist {
			logx.WithContext(ctx).Infof("ExistLotteryTimesGiftUniqueKey: %d %d %d %d", prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
			continue
		}
		exist, err = svcCtx.Dao.UserSpinTimesRecordDetailDao().Exist(ctx, &model.UserSpinTimesRecordDetail{
			UserId:              userAmountFlow.UserId,
			PromotionId:         prom.PromotionId,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.Exist failed:%v", err)
			continue
		}
		if exist {
			logx.WithContext(ctx).Infof("UserSpinTimesRecordDetailDao.Exist: %d %d %d %d", prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
			continue
		}
		cond := condCurrency
		passCondCurrencies = append(passCondCurrencies, cond)
	}

	return passCondCurrencies, nil
}

func updateUserSpinTimesRecord(ctx context.Context, promotionId, userId int64, condCurrencies []*model.LuckyWheelConditionCurrency, timezone string) error {
	if len(condCurrencies) == 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecord: no condition currencies")
		return nil
	}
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
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err = recordDao.Save(ctx, record)
			if err != nil {
				logx.WithContext(ctx).Errorf("recordDao.Save(updateRecords...) error:%v", err)
				return err
			}
			return nil
		},
		func() error {
			err = detailRecordDao.Create(ctx, createRecordDetails...)
			if err != nil {
				logx.WithContext(ctx).Errorf("detailRecordDao.Create(createRecordDetails...) error:%v", err)
				return err
			}
			for _, record := range createRecordDetails {
				err = svcCtx.Cache.LuckyWheelCache().SetLotteryTimesGiftUniqueKey(ctx, record.PromotionId, record.UserId, record.ConditionId, record.ConditionCurrencyId)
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

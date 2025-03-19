package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type LuckyWheelPrizeOperator struct {
	mixin.SessionMixin
}

func newLuckyWheelPrizeOpr(conn gorm.DB) *LuckyWheelPrizeOperator {
	opr := &LuckyWheelPrizeOperator{}
	opr.SetTable(model.TableNameLuckyWheelPrize)
	opr.SetConnection(conn)
	return opr
}

func (l *LuckyWheelPrizeOperator) GetByPromotionReferId(ctx context.Context, referId int64) ([]model.LuckyWheelPrize, error) {
	var prizes []model.LuckyWheelPrize
	return prizes, l.GetSessionContext(ctx).Where("promotion_refer_id = ?", referId).Find(&prizes).Error
}

func (l *LuckyWheelPrizeOperator) AwardPrize(ctx context.Context, userId, promotionId, prizeId, conditionId int64, transactionId, currency, timezone string) (bool, error) {
	prize := model.LuckyWheelPrize{Id: prizeId}
	awarded := true
	err := l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&prize).Error; err != nil {
			return err
		}

		// 查看奖励剩余是否足够
		if prize.Bonus+prize.AmountAwarded > prize.AmountLimit {
			awarded = false
			prize.Bonus = 0
		}
		// 找到当日的用户抽奖次数记录
		record, err := l.GetTodayUserSpinTimesRecord(ctx, tx, userId, promotionId, currency, timezone)
		if err != nil {
			return err
		}
		// 记录用户抽奖次数
		record.UsedTimes += 1
		if err := tx.Save(&record).Error; err != nil {
			return err
		}
		//创建用户抽奖详细记录
		if err := tx.Create(&model.UserSpinTimesDetailRecord{
			UserId:              userId,
			PromotionId:         promotionId,
			Currency:            currency,
			ConditionId:         conditionId,
			ConditionCurrencyId: 0,
			PrizeId:             prizeId,
			Times:               1,
			OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
		}).Error; err != nil {
			return err
		}

		if prize.Bonus > 0 {
			// 记录累计送出的奖励
			if err := tx.Table(model.TableNameLuckyWheelPrize).Where(&prize).Update("amount_awarded", prize.AmountAwarded+prize.Bonus).Error; err != nil {
				return err
			}
			// 记录奖励流水
			txn := model.PromotionTransaction{
				TransactionId:       transactionId,
				UserId:              userId,
				PromotionId:         promotionId,
				ConditionId:         conditionId,
				ConditionCurrencyId: prizeId,
				Amount:              decimal.NewFromInt(prize.Bonus),
				Currency:            currency,
				Key:                 int32(promotion.PromotionType_PromotionTypeLuckyWheel),
			}
			if err := tx.Create(&txn).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return awarded, err
}

func (l *LuckyWheelPrizeOperator) GetTodayUserSpinTimesRecord(ctx context.Context, db *gorm.DB, userId, promotionId int64, currency, timezone string) (*model.UserSpinTimesRecord, error) {
	// 记录用户抽奖次数
	if db == nil {
		db = l.GetSessionContext(ctx)
	}
	where := model.UserSpinTimesRecord{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	}

	start, end := GetStartAndEndOfTodayByTimezone(timezone)

	var record model.UserSpinTimesRecord
	err := db.Where(&where).Where(CreateTimeBetweenScope(start, end)).First(&record).Error
	if err == nil {
		record.UsedTimes += 1
		record.ResidueTimes -= 1
		db.Save(&record)
		return &record, nil
	} else {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		//没有找到今日的记录，则新生成一个，首先找到前面日期的记录
		var lastRecord model.UserSpinTimesRecord
		newRecord := model.UserSpinTimesRecord{
			UserId:      userId,
			PromotionId: promotionId,
			Currency:    currency,
		}
		err = db.Where(&where).Order("id DESC").First(&lastRecord).Error
		if err == nil {
			newRecord.LastDayResidueTimes = lastRecord.ResidueTimes
			newRecord.ResidueTimes = lastRecord.ResidueTimes
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}

		if err := db.Create(&newRecord).Error; err != nil {
			return nil, err
		}
		return &newRecord, nil
	}
}

func GetStartAndEndOfTodayByTimezone(timezone string) (int64, int64) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
	return start, end
}

package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

func (l *LuckyWheelPrizeOperator) Get(ctx context.Context, id int64) (*model.LuckyWheelPrize, error) {
	var prize *model.LuckyWheelPrize
	return prize, l.GetSessionContext(ctx).Where("id = ?", id).First(&prize).Error
}

func (l *LuckyWheelPrizeOperator) GetByModel(ctx context.Context, where *model.LuckyWheelPrize) ([]*model.LuckyWheelPrize, error) {
	var prizes []*model.LuckyWheelPrize
	return prizes, l.GetSessionContext(ctx).Where(where).Find(&prizes).Error
}

func (l *LuckyWheelPrizeOperator) AwardPrize(ctx context.Context, userId, promotionId, prizeId, conditionId, companyId int64, transactionId, currency, timezone string) (bool, error) {
	prize := model.LuckyWheelPrize{Id: prizeId}
	awarded := true
	err := l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&prize).Error; err != nil {
			return err
		}

		// 查看奖励剩余是否足够, 如果不够就随机另一个奖项
		if prize.Bonus+prize.AmountAwarded > prize.AmountLimit {
			awarded = false
		}
		// 找到当日的用户抽奖次数记录
		record, err := l.GetTodayUserSpinTimesRecord(ctx, tx, userId, promotionId, currency, timezone)
		if err != nil {
			return err
		}
		// 记录用户抽奖次数
		record.UsedTimes += 1
		record.ResidueTimes -= 1
		if err := tx.Table(model.TableNameUserSpinTimesRecord).Save(&record).Error; err != nil {
			return err
		}

		var lastRecordDetail model.UserSpinTimesRecordDetail
		if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Where(&model.UserSpinTimesRecordDetail{
			UserId:      userId,
			PromotionId: promotionId,
			Currency:    currency,
			ConditionId: conditionId,
		}).Last(&lastRecordDetail).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if lastRecordDetail.ConditionCurrencyId > 0 {
			lastRecordDetail.ConditionCurrencyId = 0
		}
		//创建用户抽奖详细记录
		if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Create(&model.UserSpinTimesRecordDetail{
			UserId:              userId,
			PromotionId:         promotionId,
			Currency:            currency,
			ConditionId:         conditionId,
			ConditionCurrencyId: lastRecordDetail.ConditionCurrencyId - 1,
			PrizeId:             prizeId,
			Times:               1,
			OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
		}).Error; err != nil {
			return err
		}

		if awarded {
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
				CompanyId:           companyId,
			}
			if err := tx.Table(model.TableNamePromotionTransaction).Create(&txn).Error; err != nil {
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

	start, end :=
		instrument.GetStartAndEndOfTodayByTimezone(timezone)

	var record model.UserSpinTimesRecord
	err := db.Table(model.TableNameUserSpinTimesRecord).Where(&where).Scopes(CreateTimeBetweenScope(start, end)).First(&record).Error
	if err == nil {
		return &record, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	db = l.GetSessionContext(ctx)
	//没有找到今日的记录，则新生成一个，首先找到前面日期的记录
	var lastRecord model.UserSpinTimesRecord
	newRecord := model.UserSpinTimesRecord{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	}
	err = db.Table(model.TableNameUserSpinTimesRecord).Where(&where).Order("id DESC").First(&lastRecord).Error
	if err == nil {
		newRecord.LastDayResidueTimes = lastRecord.ResidueTimes
		newRecord.ResidueTimes = lastRecord.ResidueTimes
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return &newRecord, nil

}

func (l *LuckyWheelPrizeOperator) AwardPrizeForAutoLottery(ctx context.Context, prizeId, conditionId, companyId int64, transactionId string, record *model.UserSpinTimesRecord, originPrize *model.LuckyWheelPrize) (bool, error) {
	prize := model.LuckyWheelPrize{Id: prizeId}
	newRecord := model.UserSpinTimesRecord{Id: record.Id}
	awarded := true
	err := l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&prize).Error; err != nil {
			return err
		}
		originPrize.AmountAwarded = prize.AmountAwarded
		// 查看奖励剩余是否足够, 如果不够就随机另一个奖项
		if prize.Bonus+prize.AmountAwarded > prize.AmountLimit {
			awarded = false
			return nil
		}
		if err := tx.Table(model.TableNameUserSpinTimesRecord).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&newRecord).Error; err != nil {
			return err
		}
		record.ResidueTimes = newRecord.ResidueTimes
		if newRecord.ResidueTimes == 0 {
			awarded = false
			return nil
		}
		// 记录用户抽奖次数
		record.UsedTimes = newRecord.UsedTimes + 1
		record.ResidueTimes = newRecord.ResidueTimes - 1
		if err := tx.Table(model.TableNameUserSpinTimesRecord).Save(&record).Error; err != nil {
			return err
		}
		var lastRecordDetail model.UserSpinTimesRecordDetail
		if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Where(&model.UserSpinTimesRecordDetail{
			UserId:      record.UserId,
			PromotionId: record.PromotionId,
			Currency:    record.Currency,
			ConditionId: conditionId,
		}).Last(&lastRecordDetail).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if lastRecordDetail.ConditionCurrencyId > 0 {
			lastRecordDetail.ConditionCurrencyId = 0
		}
		//创建用户抽奖详细记录
		if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Create(&model.UserSpinTimesRecordDetail{
			UserId:              record.UserId,
			PromotionId:         record.PromotionId,
			Currency:            record.Currency,
			ConditionId:         conditionId,
			ConditionCurrencyId: lastRecordDetail.ConditionCurrencyId - 1,
			PrizeId:             prizeId,
			Times:               1,
			OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
		}).Error; err != nil {
			return err
		}

		if awarded {
			// 记录累计送出的奖励
			if err := tx.Table(model.TableNameLuckyWheelPrize).Where(&prize).Update("amount_awarded", prize.AmountAwarded+prize.Bonus).Error; err != nil {
				return err
			}
			originPrize.AmountAwarded = prize.AmountAwarded + prize.Bonus
			// 记录奖励流水
			txn := model.PromotionTransaction{
				TransactionId:       transactionId,
				UserId:              record.UserId,
				PromotionId:         record.PromotionId,
				ConditionId:         conditionId,
				ConditionCurrencyId: prizeId,
				Amount:              decimal.NewFromInt(prize.Bonus),
				Currency:            record.Currency,
				Key:                 int32(promotion.PromotionType_PromotionTypeLuckyWheel),
				CompanyId:           companyId,
			}
			if err := tx.Table(model.TableNamePromotionTransaction).Create(&txn).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return awarded, err
}

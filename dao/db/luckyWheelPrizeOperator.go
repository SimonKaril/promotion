package db

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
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

func (l *LuckyWheelPrizeOperator) AwardPrize(ctx context.Context, userId, promotionId, prizeId, conditionId, companyId int64, transactionId, newUniqueKey, currency, timezone string) (bool, error) {
	prize := model.LuckyWheelPrize{Id: prizeId}
	awarded := true
	err := l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&prize).Error; err != nil {
			return err
		}

		// 查看奖励剩余是否足够, 如果不够就随机另一个奖项
		if (prize.AmountLimit > 0 && prize.Bonus+prize.AmountAwarded > prize.AmountLimit) || (prize.Extra.Data().TimesLimit > 0 && prize.Extra.Data().TimesAwarded >= prize.Extra.Data().TimesLimit) {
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

		//创建用户抽奖详细记录
		if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Create(&model.UserSpinTimesRecordDetail{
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

		if awarded {
			// 记录累计送出的奖励
			extra := prize.Extra.Data()
			extra.TimesAwarded += 1
			if err := tx.Table(model.TableNameLuckyWheelPrize).Where(&prize).Updates(model.LuckyWheelPrize{
				AmountAwarded: prize.AmountAwarded + prize.Bonus,
				Extra:         datatypes.NewJSONType(extra),
			}).Error; err != nil {
				return err
			}
			// 记录奖励流水：插入时显式塞 status=0(Pending)，等下游 disbursement workflow
			// 跑完 GrantPromotion 才把 status 翻 1(Granted)，失败则 soft-delete + status=2(Failed)
			pendingStatus := promEnum.PromotionTransactionStatusPending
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
				NewUniqueKey:        newUniqueKey,
				Status:              &pendingStatus,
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

	start, end := GetStartAndEndOfTodayByTimezone(timezone)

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
		CreateDate:  GetTodayTimeByTimezone(timezone),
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
		// 这里是获取最新的prize的已奖励次数
		originPrize.AmountAwarded = prize.AmountAwarded
		originPrize.Extra = datatypes.NewJSONType(model.LuckyWheelPrizeExtra{
			TimesLimit:   prize.Extra.Data().TimesLimit,
			TimesAwarded: prize.Extra.Data().TimesAwarded,
		})
		// 查看奖励剩余是否足够, 如果不够就随机另一个奖项
		if (prize.AmountLimit > 0 && prize.Bonus+prize.AmountAwarded > prize.AmountLimit) || (prize.Extra.Data().TimesLimit > 0 && prize.Extra.Data().TimesAwarded >= prize.Extra.Data().TimesLimit) {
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
		if awarded {
			// 记录累计送出的奖励
			extra := prize.Extra.Data()
			extra.TimesAwarded += 1
			if err := tx.Table(model.TableNameLuckyWheelPrize).Where(&prize).Updates(model.LuckyWheelPrize{
				AmountAwarded: prize.AmountAwarded + prize.Bonus,
				Extra:         datatypes.NewJSONType(extra),
			}).Error; err != nil {
				return err
			}
			originPrize.AmountAwarded = prize.AmountAwarded + prize.Bonus
			originPrize.Extra = datatypes.NewJSONType(model.LuckyWheelPrizeExtra{
				TimesLimit:   prize.Extra.Data().TimesLimit,
				TimesAwarded: prize.Extra.Data().TimesAwarded + 1,
			})
			// 记录奖励流水：和 AwardPrize 一样，status=0(Pending)，由 disbursement workflow 翻态
			pendingStatus := promEnum.PromotionTransactionStatusPending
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
				Source:              promEnum.PromotionAwardSourceAutoSpin,
				Status:              &pendingStatus,
			}
			if err := tx.Table(model.TableNamePromotionTransaction).Create(&txn).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return awarded, err
}

// 根据AwardedResetPeriod和LastResetTime重置AwardedTimes，参数now为当前时间且需要设定好时区
func (l *LuckyWheelPrizeOperator) ResetPrizeAwardedTimes(ctx context.Context, prizeId int64, now time.Time) error {
	prize := model.LuckyWheelPrize{Id: prizeId}
	err := l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&prize).Error; err != nil {
			return err
		}
		switch prize.AwardedResetPeriod {
		case 0:
			return nil
		case 1:
			// 对比当前时间与上一次重置时间，如果不是同一天，则重置
			if prize.LastResetTime.Day() != now.Day() {
				prize.LastResetTime = now
			}
		case 7:
			// 对比当前时间与上一次重置时间，如果不是同一周，则重置
			year, week := prize.LastResetTime.ISOWeek()
			nowYear, nowWeek := now.ISOWeek()
			if year != nowYear || week != nowWeek {
				prize.LastResetTime = now
			}
		case 30:
			// 对比当前时间与上一次重置时间，如果不是同一个月，则重置
			if prize.LastResetTime.Month() != now.Month() || prize.LastResetTime.Year() != now.Year() {
				prize.LastResetTime = now
			}
		default:
			logx.Errorf("invalid awarded reset period: %+v", prize)
			return nil
		}
		extra := prize.Extra.Data()
		extra.TimesAwarded = 0
		prize.Extra = datatypes.NewJSONType(extra)
		return tx.Table(model.TableNameLuckyWheelPrize).Where(&prize).Updates(model.LuckyWheelPrize{Extra: datatypes.NewJSONType(extra)}).Error
	})
	return err
}

func GetStartAndEndOfTodayByTimezone(timezone string) (int64, int64) {
	//now := time.Now().UTC()
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
	return start, end
}

func GetTodayTimeByTimezone(timezone string) time.Time {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc)
}

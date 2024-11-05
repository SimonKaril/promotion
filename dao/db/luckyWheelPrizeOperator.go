package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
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

func (l *LuckyWheelPrizeOperator) GetByPromotionReferId(ctx context.Context, referId int64) ([]model.LuckyWheelPrize, error) {
	var prizes []model.LuckyWheelPrize
	return prizes, l.GetSessionContext(ctx).Where("promotion_refer_id = ?", referId).Find(&prizes).Error
}

func (l *LuckyWheelPrizeOperator) AwardPrize(ctx context.Context, userId, promotionId, prizeId int64, transactionId, currency string) (bool, error) {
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
		// 记录用户抽奖次数
		userSpin := model.UserSpins{
			UserId:      userId,
			PromotionId: promotionId,
			Bonus:       prize.Bonus,
			PrizeId:     prize.Id,
		}
		if err := tx.Table(model.TableNameUserSpins).Create(&userSpin).Error; err != nil {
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
				ConditionId:         prizeId,
				ConditionCurrencyId: 0, // conditionCurrencyId为0因为转盘活动奖励金不依赖条件，conditionCurrency只决定抽奖次数
				Amount:              decimal.NewFromInt(prize.Bonus),
				Currency:            currency,
				Key:                 int32(promotion.PromotionType_PromotionTypeLuckyWheel),
			}
			if err := tx.Table(model.TableNamePromotionTransaction).Create(&txn).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return awarded, err
}

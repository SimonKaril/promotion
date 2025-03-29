package subscriber

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

func (p *MQSubHandler) getMeetLuckyWheelCondCurrencies(ctx context.Context, depositAmount decimal.Decimal, userAmountFlow *model.UserAmountFlow, prom *model.LuckyWheelPromotion) []*model.LuckyWheelConditionCurrency {
	currencyToCondCurrencies := getLuckyWheelLotteryTimesAward(prom)
	condCurrencies, ok := currencyToCondCurrencies[userAmountFlow.Currency]
	if !ok {
		return nil
	}

	passCondCurrencies := make([]*model.LuckyWheelConditionCurrency, 0)
	for _, condCurrency := range condCurrencies {
		//检查 累计充值要求
		if !condCurrency.TotalAmountRequire.GreaterThanOrEqual(depositAmount) {
			continue
		}
		// 检查 流水要求
		if !condCurrency.TotalFlowAmountRequire.GreaterThan(userAmountFlow.PromotionAmountFlow.Add(userAmountFlow.WithdrawAmountFlow)) {
			continue
		}

		//不需要检查 提款流水要求，在外层已检查过
		//还要检查是否detailRecord已经发放过该奖励了，如果发放过就不在发放, 查詢的次數太多，加入到redis中
		exist, err := p.svcCtx.Cache.LuckyWheelCache().ExistLotteryTimesGiftUniqueKey(ctx, prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
		if err == nil && exist {
			continue
		}
		exist, err = p.svcCtx.Dao.UserSpinTimesRecordDetailDao().Exist(ctx, &model.UserSpinTimesRecordDetail{
			UserId:              userAmountFlow.UserId,
			PromotionId:         prom.PromotionId,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.Exist failed:%v", err)
			continue
		}
		cond := condCurrency
		passCondCurrencies = append(passCondCurrencies, cond)
		err = p.svcCtx.Cache.LuckyWheelCache().SetLotteryTimesGiftUniqueKey(ctx, prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
		if err != nil {
			logx.WithContext(ctx).Errorf("LuckyWheelCache.SetLotteryTimesGiftUniqueKey failed:%v", err)
			continue
		}
	}

	return passCondCurrencies
}

func (p *MQSubHandler) updateUserSpinTimesRecord(ctx context.Context, promotionId, userId int64, condCurrencies []*model.LuckyWheelConditionCurrency) error {
	if len(condCurrencies) == 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecord: no condition currencies")
		return nil
	}
	currency := condCurrencies[0].Currency
	//检查是否今日已有 user_spin_times_record, 没有则创建, 有就更新
	record, err := p.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(ctx, nil, userId, promotionId, currency, "")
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
	record.SystemGiftTimes += giftTimes
	record.ResidueTimes += giftTimes

	//更新數據庫
	recordDao := p.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := p.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err = p.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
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
			return nil
		},
	})
	if err != nil {
		return err
	}

	return nil
}

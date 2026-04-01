package dto

import (
	"encoding/json"
	"time"

	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/types/promotion"
)

func DepositPromotionDto(m *model.DepositPromotion) *promotion.DepositPromotion {
	return &promotion.DepositPromotion{
		Id:                            m.Id,
		PromotionId:                   m.PromotionId,
		Promotion:                     PromotionDto(&m.Promotion),
		DepositPromotionConditionList: depositPromotionConditionListDto(m.DepositPromotionConditionList),
		DepositConfigIdList:           m.DepositConfigIdList,
		CreatorId:                     m.CreatorId,
		UpdaterId:                     m.UpdaterId,
		CreateTime:                    m.CreateTime,
		UpdateTime:                    m.UpdateTime,
		LimitAmountFlow:               m.Extra.Data().LimitAmountFlow,
	}
}

func PromotionDto(m *model.Promotion) *promotion.Promotion {
	if m == nil {
		return nil
	}
	var promotionLimit map[string]int64
	_ = json.Unmarshal(m.DailyPromotionLimit, &promotionLimit)

	extra := m.Extra.Data()

	localizedContents := make(map[string]*promotion.LocalizedContent)
	for k, v := range extra.Contents {
		localizedContents[k] = &promotion.LocalizedContent{
			Title:       v.Title,
			ImageLink:   v.ImageLink,
			Description: v.Description,
		}
	}

	return &promotion.Promotion{
		Id:                   m.Id,
		Key:                  promotion.PromotionType(m.Key),
		CompanyId:            m.CompanyId,
		EventStart:           m.EventStart,
		EventEnd:             m.EventEnd,
		MemberCreateStart:    m.MemberCreateStart,
		MemberCreateEnd:      m.MemberCreateEnd,
		CurrencyCode:         m.CurrencyCode,
		TypeList:             m.TypeList,
		BankTypeList:         m.BankTypeList,
		Sort:                 m.Sort,
		DailyPromotionLimit:  promotionLimit,
		ImageLink:            m.ImageLink,
		Description:          m.Description,
		Title:                m.Title,
		Disabled:             m.Disabled,
		ShowSwitch:           m.ShowSwitch,
		GameTypeList:         gameTypeListDto(m.GameTypeList),
		CreateTime:           m.CreateTime,
		UpdateTime:           m.UpdateTime,
		Mode:                 m.Mode,
		Join:                 m.Join,
		RequireEveryCurrency: m.RequireEveryCurrency,
		LocalizedContents:    localizedContents,
		AutoLottery:          m.AutoLottery,
		MemberTypes:          instrument.DecodeUserTypes(m.MemberType),
	}
}

func PromotionListDto(ms []model.Promotion) []*promotion.Promotion {
	res := make([]*promotion.Promotion, len(ms))
	for i, m := range ms {
		res[i] = PromotionDto(&m)
	}
	return res
}

func gameTypeListDto(ms []model.GameType) []*promotion.GameType {
	res := make([]*promotion.GameType, 0, len(ms))
	for _, m := range ms {
		res = append(res, &promotion.GameType{
			Id:          m.Id,
			PromotionId: m.PromotionId,
			CategoryKey: m.CategoryKey,
			GameTypeKey: m.GameTypeKey,
			CreateTime:  m.CreateTime,
		})
	}
	return res
}

func depositPromotionConditionListDto(ms []model.DepositPromotionCondition) []*promotion.DepositPromotionCondition {
	res := make([]*promotion.DepositPromotionCondition, 0, len(ms))
	for _, m := range ms {
		ccs := make([]*promotion.DepositPromotionConditionCurrency, 0, len(m.CurrencyAmountInfoList))
		for _, c := range m.CurrencyAmountInfoList {
			ccs = append(ccs, &promotion.DepositPromotionConditionCurrency{
				Id:                 c.Id,
				ConditionId:        c.ConditionId,
				Currency:           c.Currency,
				AmountRequire:      c.AmountRequire.IntPart(),
				TotalAmountRequire: c.TotalAmountRequire.IntPart(),
				PromotionStable:    c.PromotionStable.IntPart(),
				PromotionMaxLimit:  c.PromotionMaxLimit.IntPart(),
			})
		}
		res = append(res, &promotion.DepositPromotionCondition{
			Id:                                    m.Id,
			PromotionReferId:                      m.PromotionReferId,
			TotalAmountRequireDateRangeLimit:      m.TotalAmountRequireDateRangeLimit,
			DepositPromotionConditionCurrencyList: ccs,
			//TotalAmountRequire:                   m.TotalAmountRequire.IntPart(),
			//AmountRequire:                        m.AmountRequire.IntPart(),
			//PromotionStable:                      m.PromotionStable.IntPart(),
			PromotionPercent: m.PromotionPercent.String(),
			//PromotionMaxLimit:                    m.PromotionMaxLimit.IntPart(),
			CashRequireAmountFlowMultiplier:      int32(m.CashRequireAmountFlowMultiplier.IntPart()),
			PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
			PromotionDateRangeLimit:              m.PromotionDateRangeLimit,
			PromotionTimesLimit:                  m.PromotionTimesLimit,
			CreateTime:                           m.CreateTime,
			UpdateTime:                           m.UpdateTime,
		})
	}
	return res
}

func FirstDepositPromotionDto(m *model.FirstDepositPromotion) *promotion.FirstDepositPromotion {
	return &promotion.FirstDepositPromotion{
		Id:                                 m.Id,
		PromotionId:                        m.PromotionId,
		Promotion:                          PromotionDto(&m.Promotion),
		FirstDepositPromotionConditionList: firstDepositPromotionConditionListDto(m.FirstDepositPromotionConditionList),
		DepositConfigIdList:                m.DepositConfigIdList,
		CreatorId:                          m.CreatorId,
		UpdaterId:                          m.UpdaterId,
		CreateTime:                         m.CreateTime,
		UpdateTime:                         m.UpdateTime,
		LimitAmountFlow:                    m.Extra.Data().LimitAmountFlow,
	}
}

func firstDepositPromotionConditionListDto(ms []model.FirstDepositPromotionCondition) []*promotion.FirstDepositPromotionCondition {
	res := make([]*promotion.FirstDepositPromotionCondition, 0, len(ms))
	for _, m := range ms {
		ccs := make([]*promotion.FirstDepositPromotionConditionCurrency, 0, len(m.CurrencyAmountInfoList))
		for _, c := range m.CurrencyAmountInfoList {
			ccs = append(ccs, &promotion.FirstDepositPromotionConditionCurrency{
				Id:                c.Id,
				ConditionId:       c.ConditionId,
				Currency:          c.Currency,
				AmountRequire:     c.AmountRequire.IntPart(),
				PromotionStable:   c.PromotionStable.IntPart(),
				PromotionMaxLimit: c.PromotionMaxLimit.IntPart(),
			})
		}
		res = append(res, &promotion.FirstDepositPromotionCondition{
			Id:               m.Id,
			PromotionReferId: m.PromotionReferId,
			FirstDepositPromotionConditionCurrencyList: ccs,
			//AmountRequire:                        m.AmountRequire.IntPart(),
			//PromotionStable:                      m.PromotionStable.IntPart(),
			PromotionPercent: int32(m.PromotionPercent.IntPart()),
			//PromotionMaxLimit:                    m.PromotionMaxLimit.IntPart(),
			CashRequireAmountFlowMultiplier:      int32(m.CashRequireAmountFlowMultiplier.IntPart()),
			PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
			CreateTime:                           m.CreateTime,
			UpdateTime:                           m.UpdateTime,
		})
	}
	return res
}

func RegisterPromotionDto(m *model.RegisterPromotion) *promotion.RegisterPromotion {
	return &promotion.RegisterPromotion{
		Id:                             m.Id,
		PromotionId:                    m.PromotionId,
		Promotion:                      PromotionDto(&m.Promotion),
		RegisterPromotionConditionList: registerPromotionConditionListDto(m.RegisterPromotionConditionList),
		CreatorId:                      m.CreatorId,
		UpdaterId:                      m.UpdaterId,
		CreateTime:                     m.CreateTime,
		UpdateTime:                     m.UpdateTime,
	}
}

func registerPromotionConditionListDto(ms []model.RegisterPromotionCondition) []*promotion.RegisterPromotionCondition {
	res := make([]*promotion.RegisterPromotionCondition, 0, len(ms))
	for _, m := range ms {
		ccs := make([]*promotion.RegisterPromotionConditionCurrency, 0, len(m.CurrencyAmountInfoList))
		for _, c := range m.CurrencyAmountInfoList {
			ccs = append(ccs, &promotion.RegisterPromotionConditionCurrency{
				Id:              c.Id,
				ConditionId:     c.ConditionId,
				Currency:        c.Currency,
				PromotionStable: c.PromotionStable.IntPart(),
			})
		}
		res = append(res, &promotion.RegisterPromotionCondition{
			Id:                m.Id,
			PromotionReferId:  m.PromotionReferId,
			MemberCreateStart: m.MemberCreateStart,
			MemberCreateEnd:   m.MemberCreateEnd,
			//PromotionStable:                      m.PromotionStable.IntPart(),
			RegisterPromotionConditionCurrencyList: ccs,
			PromotionRequireAmountFlowMultiplier:   int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
			CreateTime:                             m.CreateTime,
			UpdateTime:                             m.UpdateTime,
		})
	}
	return res
}

func InvitePromotionDto(m *model.InvitePromotion) *promotion.InvitationPromotion {
	ccs := make([]*promotion.InvitePromotionCustomCurrency, 0, len(m.InvitePromotionCustom.CurrencyAmountInfoList))
	for _, c := range m.InvitePromotionCustom.CurrencyAmountInfoList {
		ccs = append(ccs, &promotion.InvitePromotionCustomCurrency{
			Id:                      c.Id,
			InvitePromotionCustomId: c.InvitePromotionCustomId,
			Currency:                c.Currency,
			DepositThreshold:        c.DepositAmountThreshold.IntPart(),
			BetThreshold:            c.BetAmountThreshold.IntPart(),
			RewardAmount:            c.RewardAmount.IntPart(),
		})
	}
	return &promotion.InvitationPromotion{
		Id:                           m.Id,
		PromotionId:                  m.PromotionId,
		Promotion:                    PromotionDto(&m.Promotion),
		InvitePromotionConditionList: invitePromotionConditionList(m.InvitationPromotionConditionList),
		InvitePromotionCustom: &promotion.InvitePromotionCustom{
			Id:                   m.InvitePromotionCustom.Id,
			PromotionReferId:     m.InvitePromotionCustom.PromotionReferId,
			IsInviteePromotionOn: m.InvitePromotionCustom.IsInviteePromotionOn,
			DateRangeLimit:       m.InvitePromotionCustom.DateRangeLimit,
			//DepositThreshold:                     m.InvitePromotionCustom.DepositAmountThreshold.IntPart(),
			//BetThreshold:                         m.InvitePromotionCustom.BetAmountThreshold.IntPart(),
			//RewardAmount:                         m.InvitePromotionCustom.RewardAmount.IntPart(),
			InvitePromotionCustomCurrencyList:    ccs,
			PromotionRequireAmountFlowMultiplier: int32(m.InvitePromotionCustom.PromotionRequireAmountFlowMultiplier.IntPart()),
		},
		CreatorId:  m.CreatorId,
		UpdaterId:  m.UpdaterId,
		CreateTime: m.CreateTime,
		UpdateTime: m.UpdateTime,
	}
}

func invitePromotionConditionList(ms []model.InvitePromotionCondition) []*promotion.InvitePromotionCondition {
	res := make([]*promotion.InvitePromotionCondition, 0, len(ms))
	for _, m := range ms {
		ccs := make([]*promotion.InvitePromotionConditionCurrency, 0, len(m.CurrencyAmountInfoList))
		for _, c := range m.CurrencyAmountInfoList {
			ccs = append(ccs, &promotion.InvitePromotionConditionCurrency{
				Id:                     c.Id,
				ConditionId:            c.InvitePromotionConditionId,
				Currency:               c.Currency,
				DepositAmountThreshold: c.DepositAmountThreshold.IntPart(),
				BetAmountThreshold:     c.BetAmountThreshold.IntPart(),
				RewardAmountPerInvitee: c.RewardAmountPerInvitee.IntPart(),
			})
		}
		res = append(res, &promotion.InvitePromotionCondition{
			Id:               m.Id,
			PromotionReferId: m.PromotionReferId,
			MinInvitees:      m.MinInvitees,
			MaxInvitees:      m.MaxInvitees,
			//DepositAmountThreshold:               m.DepositAmountThreshold.IntPart(),
			//BetAmountThreshold:                   m.BetAmountThreshold.IntPart(),
			//RewardAmountPerInvitee:               m.RewardAmountPerInvitee.IntPart(),
			InvitePromotionConditionCurrencyList: ccs,
			PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
		})
	}
	return res
}

func LuckyWheelPromotionDto(m *model.LuckyWheelPromotion) *promotion.LuckyWheelPromotion {
	return &promotion.LuckyWheelPromotion{
		Id:                               m.Id,
		PromotionId:                      m.PromotionId,
		Promotion:                        PromotionDto(&m.Promotion),
		LuckyWheelPromotionConditionList: luckyWheelConditionListDto(m.LuckyWheelConditionList),
		LuckyWheelPromotionPrizeList:     luckyWheelPrizeListDto(m.LuckyWheelPrizeList),
		DrawEndTime:                      m.Extra.Data().DrawEndTime,
		CreatorId:                        m.CreatorId,
		UpdaterId:                        m.UpdaterId,
		CreateTime:                       m.CreateTime,
		UpdateTime:                       m.UpdateTime,
	}
}

func ExternalPromotionDto(m *model.ExternalPromotion) *promotion.ExternalPromotion {
	extra := m.Extra.Data()
	prom := PromotionDto(&m.Promotion)
	return &promotion.ExternalPromotion{
		Id:           m.Id,
		Promotion:    prom,
		PromotionId:  prom.Id,
		CreatorId:    m.CreatorId,
		UpdaterId:    m.UpdaterId,
		CreateTime:   m.CreateTime,
		UpdateTime:   m.UpdateTime,
		RedirectUrlA: extra.RedirectUrlA,
		RedirectUrlB: extra.RedirectUrlB,
		UniqueCode:   extra.UniqueCode,
	}
}

func luckyWheelConditionListDto(ms []model.LuckyWheelCondition) []*promotion.LuckyWheelPromotionCondition {
	res := make([]*promotion.LuckyWheelPromotionCondition, 0, len(ms))
	for _, c := range ms {
		condCurrencies := make([]*promotion.LuckyWheelPromotionConditionCurrency, 0, len(c.CurrencyAmountInfo))
		for _, cc := range c.CurrencyAmountInfo {
			condCurrencies = append(condCurrencies, &promotion.LuckyWheelPromotionConditionCurrency{
				Id:                     cc.Id,
				ConditionId:            cc.ConditionId,
				AmountRequire:          cc.AmountRequire.IntPart(),
				TotalAmountRequire:     cc.TotalAmountRequire.IntPart(),
				TotalFlowAmountRequire: cc.TotalFlowAmountRequire.IntPart(),
				PromotionStable:        cc.PromotionStable.IntPart(),
				Currency:               c.Extra.Data().Currency,
			})
		}
		extra := c.Extra.Data()
		res = append(res, &promotion.LuckyWheelPromotionCondition{
			Id:                                   c.Id,
			PromotionReferId:                     c.PromotionReferId,
			LuckyWheelPromotionConditionCurrency: condCurrencies,
			Currency:                             extra.Currency,
			LimitedAward:                         extra.LimitedAward,
			DailyTimesLimit:                      extra.DailyTimesLimit,
			WeeklyTimesLimit:                     extra.WeeklyTimesLimit,
			MonthlyTimesLimit:                    extra.MonthlyTimesLimit,
		})
	}
	return res
}

func luckyWheelPrizeListDto(ps []model.LuckyWheelPrize) []*promotion.LuckyWheelPromotionPrize {
	res := make([]*promotion.LuckyWheelPromotionPrize, 0, len(ps))
	for _, p := range ps {
		res = append(res, LuckWheelPrizeDto(&p))
	}
	return res
}

func LuckWheelPrizeDto(m *model.LuckyWheelPrize) *promotion.LuckyWheelPromotionPrize {
	return &promotion.LuckyWheelPromotionPrize{
		Id:                                   m.Id,
		PromotionReferId:                     m.PromotionReferId,
		Amount:                               m.Bonus,
		Currency:                             m.Currency,
		PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
		Probability:                          m.Probability,
		AmountLimit:                          m.AmountLimit,
		AmountAwarded:                        m.AmountAwarded,
		TimesLimit:                           m.Extra.Data().TimesLimit,
		TimesAwarded:                         m.Extra.Data().TimesAwarded,
		AwardedResetPeriod:                   m.AwardedResetPeriod,
	}
}

func LocalizedContentsDto(LocalizedContents map[string]*promotion.LocalizedContent) model.PromotionExtra {
	extra := model.PromotionExtra{Contents: make(map[string]model.LocalizedContent)}
	for k, v := range LocalizedContents {
		extra.Contents[k] = model.LocalizedContent{
			Title:       v.Title,
			ImageLink:   v.ImageLink,
			Description: v.Description,
		}
	}

	return extra
}

func UserSpinTimesRecordDto(m *model.UserSpinTimesRecord) *promotion.UserLotteryTimesRecord {
	return &promotion.UserLotteryTimesRecord{
		Id:                  m.Id,
		UserId:              m.UserId,
		PromotionId:         m.PromotionId,
		Currency:            m.Currency,
		Timestamp:           m.CreateTime,
		LastDayResidueTimes: m.LastDayResidueTimes,
		SystemGiftTimes:     m.SystemGiftTimes,
		ManualGiftTimes:     m.ManualGiftTimes,
		UsedTimes:           m.UsedTimes,
		ResidueTimes:        m.ResidueTimes,
	}
}

func UserSpinTimesRecordDetailDto(m *model.UserSpinTimesRecordDetail) *promotion.UserLotteryTimesRecordDetail {
	detail := &promotion.UserLotteryTimesRecordDetail{
		UserId:              m.UserId,
		Operation:           promotion.LuckyWheelLotteryTimesOperation(m.OperationType),
		Timestamp:           m.CreateTime,
		Id:                  m.Id,
		PromotionId:         m.PromotionId,
		PrizeId:             m.PrizeId,
		ConditionId:         m.ConditionId,
		ConditionCurrencyId: m.ConditionCurrencyId,
	}
	switch detail.Operation {
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery, promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoLottery:
		detail.UsedTimes = m.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem, promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationManual:
		detail.GiftTimes = m.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationAutoReset:
		detail.UsedTimes = m.Times
	}

	return detail
}

func SignInPromotionDto(m *model.SignInPromotion) *promotion.SignInPromotion {
	return &promotion.SignInPromotion{
		Id:                           m.Id,
		PromotionId:                  m.PromotionId,
		Promotion:                    PromotionDto(&m.Promotion),
		SignInPromotionConditionList: signInPromotionConditionListDto(m.SignInPromotionConditionList),
		CreatorId:                    m.CreatorId,
		UpdaterId:                    m.UpdaterId,
		CreateTime:                   m.CreateTime,
		UpdateTime:                   m.UpdateTime,
		ShowOnHome:                   m.Extra.Data().ShowOnHome,
		SignInPeriod:                 m.Extra.Data().SignInPeriod,
		ManualSignIn:                 m.Extra.Data().ManualSignIn,
		AvailableReceiptDayLimit:     m.Extra.Data().AvailableReceiptDayLimit,
	}
}

func signInPromotionConditionListDto(ms []model.SignInPromotionCondition) []*promotion.SignInPromotionCondition {
	res := make([]*promotion.SignInPromotionCondition, 0, len(ms))
	for _, m := range ms {
		ccs := make([]*promotion.SignInPromotionConditionCurrency, 0, len(m.CurrencyAmountInfoList))
		for _, c := range m.CurrencyAmountInfoList {
			ccs = append(ccs, &promotion.SignInPromotionConditionCurrency{
				Id:                                   c.Id,
				ConditionId:                          c.ConditionId,
				Currency:                             c.Currency,
				AmountRequire:                        c.AmountRequire.String(),
				TotalAmountRequire:                   c.TotalAmountRequire.String(),
				TotalFlowAmountRequire:               c.TotalFlowAmountRequire.String(),
				PromotionRequireAmountFlowMultiplier: c.Extra.Data().PromotionRequireAmountFlowMultiplier,
				PromotionStable:                      c.PromotionStable.String(),
			})
		}
		res = append(res, &promotion.SignInPromotionCondition{
			Id:                                   m.Id,
			TotalAmountRequireDateRangeLimit:     m.TotalAmountRequireDateRangeLimit,
			SignInPromotionConditionCurrencyList: ccs,
		})
	}
	return res
}

func SignInPromotionRewardsDto(rewards []*model.UserSignInReward) []*promotion.PromotionReward {
	promRewards := make([]*promotion.PromotionReward, 0, len(rewards))
	for _, reward := range rewards {
		promRewards = append(promRewards, signInPromotionRewardDto(reward))
	}

	return promRewards
}

func signInPromotionRewardDto(reward *model.UserSignInReward) *promotion.PromotionReward {
	c := reward.Extra.Data().ConditionCurrency
	r := &promotion.PromotionReward{
		Id:              reward.ID,
		TransactionId:   reward.TransactionID,
		UserId:          reward.UserID,
		PromotionId:     reward.PromotionID,
		PromotionTitle:  reward.PromotionTitle,
		Source:          int32(reward.Source),
		Key:             int32(reward.Key),
		WaitCollectTime: reward.WaitCollectTime,
		ExpireTime:      reward.ExpireTime,
		CollectedTime:   reward.CollectedTime,
		AwardStatus:     promotion.SignInAwardStatus(reward.AwardStatus),
		CurrencyCondition: &promotion.SignInPromotionConditionCurrency{
			Id:                                   c.Id,
			ConditionId:                          c.ConditionId,
			Currency:                             c.Currency,
			AmountRequire:                        c.AmountRequire.String(),
			TotalAmountRequire:                   c.TotalAmountRequire.String(),
			TotalFlowAmountRequire:               c.TotalFlowAmountRequire.String(),
			PromotionStable:                      c.PromotionStable.String(),
			PromotionRequireAmountFlowMultiplier: c.Extra.Data().PromotionRequireAmountFlowMultiplier,
		},
		TotalAmountRequireDateRangeLimit: reward.Extra.Data().TotalAmountRequireDateRangeLimit,
		Remark:                           reward.Remark,
		CompanyId:                        reward.CompanyID,
		CreatorId:                        reward.CreatorID,
		CreateTime:                       reward.CreateTime,
		UpdaterId:                        reward.UpdaterID,
		ProcessTime:                      reward.ProcessTime,
	}

	return r
}

func SignInRewardsDto(rewards []*model.UserSignInReward) []*promotion.SignInAward {
	awards := make([]*promotion.SignInAward, 0, len(rewards))
	for _, reward := range rewards {
		awards = append(awards, SignInRewardDto(reward))
	}

	return awards
}

func SignInRewardDto(reward *model.UserSignInReward) *promotion.SignInAward {
	data := reward.Extra.Data()
	r := &promotion.SignInAward{
		Id:                        reward.ID,
		Currency:                  data.ConditionCurrency.Currency,
		Amount:                    data.ConditionCurrency.PromotionStable.String(),
		AwardAmountFlowMultiplier: data.ConditionCurrency.TotalFlowAmountRequire.String(),
		AwardStatus:               promotion.SignInAwardStatus(reward.AwardStatus),
	}
	if reward.ExpireTime <= time.Now().UnixMilli() {
		r.AwardStatus = promotion.SignInAwardStatus_SignInAwardStatusExpired
	}
	return r
}

func UserSignInRewardsDto(rewards []*model.UserSignInReward) []*promotion.UserSignInReward {
	awards := make([]*promotion.UserSignInReward, 0, len(rewards))
	for _, reward := range rewards {
		awards = append(awards, UserSignInRewardDto(reward))
	}

	return awards
}

func UserSignInRewardDto(reward *model.UserSignInReward) *promotion.UserSignInReward {
	return &promotion.UserSignInReward{
		Key:           int64(promotion.PromotionType_PromotionTypeSignIn),
		PromotionId:   reward.PromotionID,
		Award:         SignInRewardDto(reward),
		TransactionId: reward.TransactionID,
		Deadline:      reward.ExpireTime,
	}
}

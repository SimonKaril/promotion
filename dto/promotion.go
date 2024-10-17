package dto

import (
	"git.168tzi.com/cash/promotion/dao/model"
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
	}
}

func PromotionDto(m *model.Promotion) *promotion.Promotion {
	if m == nil {
		return nil
	}
	return &promotion.Promotion{
		Id:                  m.Id,
		Key:                 promotion.PromotionType(m.Key),
		CompanyId:           m.CompanyId,
		EventStart:          m.EventStart,
		EventEnd:            m.EventEnd,
		MemberCreateStart:   m.MemberCreateStart,
		MemberCreateEnd:     m.MemberCreateEnd,
		CurrencyCode:        m.CurrencyCode,
		TypeList:            m.TypeList,
		Sort:                m.Sort,
		DailyPromotionLimit: m.DailyPromotionLimit,
		ImageLink:           m.ImageLink,
		Description:         m.Description,
		Title:               m.Title,
		Disabled:            m.Disabled,
		GameTypeList:        gameTypeListDto(m.GameTypeList),
		CreateTime:          m.CreateTime,
		UpdateTime:          m.UpdateTime,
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
			Type:        m.Type,
			SubType:     m.SubType,
			CreateTime:  m.CreateTime,
		})
	}
	return res
}

func depositPromotionConditionListDto(ms []model.DepositPromotionCondition) []*promotion.DepositPromotionCondition {
	res := make([]*promotion.DepositPromotionCondition, 0, len(ms))
	for _, m := range ms {
		res = append(res, &promotion.DepositPromotionCondition{
			Id:                                   m.Id,
			PromotionReferId:                     m.PromotionReferId,
			TotalAmountRequireDateRangeLimit:     m.TotalAmountRequireDateRangeLimit,
			TotalAmountRequire:                   m.TotalAmountRequire.IntPart(),
			AmountRequire:                        m.AmountRequire.IntPart(),
			PromotionStable:                      m.PromotionStable.IntPart(),
			PromotionPercent:                     int32(m.PromotionPercent.IntPart()),
			PromotionMaxLimit:                    m.PromotionMaxLimit.IntPart(),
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
	}
}

func firstDepositPromotionConditionListDto(ms []model.FirstDepositPromotionCondition) []*promotion.FirstDepositPromotionCondition {
	res := make([]*promotion.FirstDepositPromotionCondition, 0, len(ms))
	for _, m := range ms {
		res = append(res, &promotion.FirstDepositPromotionCondition{
			Id:                                   m.Id,
			PromotionReferId:                     m.PromotionReferId,
			AmountRequire:                        m.AmountRequire.IntPart(),
			PromotionStable:                      m.PromotionStable.IntPart(),
			PromotionPercent:                     int32(m.PromotionPercent.IntPart()),
			PromotionMaxLimit:                    m.PromotionMaxLimit.IntPart(),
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
		res = append(res, &promotion.RegisterPromotionCondition{
			Id:                                   m.Id,
			PromotionReferId:                     m.PromotionReferId,
			MemberCreateStart:                    m.MemberCreateStart,
			MemberCreateEnd:                      m.MemberCreateEnd,
			PromotionStable:                      m.PromotionStable.IntPart(),
			PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
			CreateTime:                           m.CreateTime,
			UpdateTime:                           m.UpdateTime,
		})
	}
	return res
}

func InvitePromotionDto(m *model.InvitePromotion) *promotion.InvitationPromotion {
	return &promotion.InvitationPromotion{
		Id:                           m.Id,
		PromotionId:                  m.PromotionId,
		Promotion:                    PromotionDto(&m.Promotion),
		InvitePromotionConditionList: invitePromotionConditionList(m.InvitationPromotionConditionList),
		InvitePromotionCustom: &promotion.InvitePromotionCustom{
			Id:                                   m.InvitePromotionCustom.Id,
			PromotionReferId:                     m.InvitePromotionCustom.PromotionReferId,
			ApplicableUserTypes:                  m.InvitePromotionCustom.ApplicableUserTypes,
			IsInviteePromotionOn:                 m.InvitePromotionCustom.IsInviteePromotionOn,
			DateRangeLimit:                       m.InvitePromotionCustom.DateRangeLimit,
			DepositThreshold:                     m.InvitePromotionCustom.DepositAmountThreshold.IntPart(),
			BetThreshold:                         m.InvitePromotionCustom.BetAmountThreshold.IntPart(),
			RewardAmount:                         m.InvitePromotionCustom.RewardAmount.IntPart(),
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
		res = append(res, &promotion.InvitePromotionCondition{
			Id:                                   m.Id,
			PromotionReferId:                     m.PromotionReferId,
			MinInvitees:                          m.MinInvitees,
			MaxInvitees:                          m.MaxInvitees,
			DepositAmountThreshold:               m.DepositAmountThreshold.IntPart(),
			BetAmountThreshold:                   m.BetAmountThreshold.IntPart(),
			RewardAmountPerInvitee:               m.RewardAmountPerInvitee.IntPart(),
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
		CreatorId:                        m.CreatorId,
		UpdaterId:                        m.UpdaterId,
		CreateTime:                       m.CreateTime,
		UpdateTime:                       m.UpdateTime,
	}
}

func luckyWheelConditionListDto(ms []model.LuckyWheelCondition) []*promotion.LuckyWheelPromotionCondition {
	res := make([]*promotion.LuckyWheelPromotionCondition, 0, len(ms))
	for _, m := range ms {
		res = append(res, &promotion.LuckyWheelPromotionCondition{
			Id:                     m.Id,
			PromotionReferId:       m.PromotionReferId,
			TotalAmountRequire:     m.TotalAmountRequire.IntPart(),
			TotalFlowAmountRequire: m.TotalFlowAmountRequire.IntPart(),
			PromotionTimesLimit:    m.PromotionTimesLimit,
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
		PromotionRequireAmountFlowMultiplier: int32(m.PromotionRequireAmountFlowMultiplier.IntPart()),
		Probability:                          m.Probability,
		AmountLimit:                          m.AmountLimit,
		AmountAwarded:                        m.AmountAwarded,
	}
}

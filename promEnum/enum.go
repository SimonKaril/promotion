package promEnum

import "git.168tzi.com/cash/promotion/types/promotion"

func ListInteractivePromotionKeys() []int32 {
	return []int32{
		int32(promotion.PromotionType_PromotionTypeLuckyWheel),
	}
}

const (
	DirectMember = iota + 1
	AgentMember
)

const (
	PromotionAwardSourceInviter = iota + 1
	PromotionAwardSourceInvitee
)

const (
	PromotionStat_UnKnown    = iota
	PromotionStat_Compeleted // 已完成 - 已领取优惠
	PromotionStat_Processing // 进行中 - 未领取优惠
	PromotionStat_Interrupt  // 不可完成 - 没法完成
	PromotionStat_TimeOut    // 活动结束
)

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
	PromotionAwardSourceAutoSpin
	PromotionAwardSourceSignIn      = 4
	PromotionAwardSourceBulkRewards = 5
)

const (
	SignInAwardNotProcess = iota
	SignInAwardProcessed
	SignInAwardGenerated
)

const (
	RewardSourcePromotion = iota + 1
)

const (
	SiteMessageSwitchOn = 1
)

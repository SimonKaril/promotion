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

// PromotionTransactionStatus* 对应 promotion_transaction.status 字段
//   - Pending: 仅 insert，gRPC 未确认
//   - Granted: gRPC 成功，最终态
//   - Failed:  gRPC 失败 + 软删（delete_time != 0），不会被 gorm 默认查询命中
const (
	PromotionTransactionStatusPending int8 = 0
	PromotionTransactionStatusGranted int8 = 1
	PromotionTransactionStatusFailed  int8 = 2
)

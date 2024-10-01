package promEnum

const (
	// 非交互活动
	DepositPromotionKey      = 1
	FirstDepositPromotionKey = 2
	RegisterPromotionKey     = 3
	InvitePromotionKey       = 4

	// 可交互活动
	LuckyWheelPromotionKey = 5
)

func ListInteractivePromotionKeys() []int {
	return []int{
		LuckyWheelPromotionKey,
	}
}

const (
	DirectMember = iota + 1
	AgentMember
)

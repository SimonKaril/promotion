package workflows

const (
	LuckyWheelPromotionWorkflowTaskQueue      = "lucky-wheel-promotion-workflow"
	LuckyWheelPromotionWorkflowID             = "lucky-wheel-workflow:%d-%s-%d"
	LuckyWheelPromotionDisbursementWorkflowID = "lucky-wheel-workflow-disbursement:%d-%s"
	DepositPromotionWorkflowID                = "deposit-workflow:%d-%s-%d"
	RegisterPromotionWorkflowID               = "register-workflow:%d-%d"
	InvitePromotionDisbursementWorkflowID     = "invite-workflow-disbursement:%d-%s"
	InvitePromotionWorkflowID                 = "invite-workflow:%d"
	SignInPromotionDisbursementWorkflowID     = "sign-in-workflow-disbursement:%d-%d"

	DepositPromotionTraceID    = "%d%s%d"
	LuckyWheelPromotionTraceID = "%d%s%d"
)

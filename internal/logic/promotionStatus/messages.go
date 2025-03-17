package promotionStatus

type PromotionMessage struct {
	EN string
	VN string
	CN string
}

var (
	DepositStatusVerificationFailed = PromotionMessage{
		EN: "unable to verify deposit status",
		VN: "không thể xác minh trạng thái tiền gửi",
		CN: "无法验证存款状态",
	}

	AlreadyDeposited = PromotionMessage{
		EN: "unable to join this promotion as you deposited before",
		VN: "không thể tham gia khuyến mãi này vì bạn đã gửi tiền trước đó",
		CN: "您曾经充值，无法参与此优惠活动",
	}

	ActiveGameWallet = PromotionMessage{
		EN: "unable to join this promotion as you have an active game wallet",
		VN: "không thể tham gia khuyến mãi này vì bạn có ví game đang hoạt động",
		CN: "您有游戏钱包正在使用中，无法参加此优惠活动",
	}

	OngoingGamePromotion = PromotionMessage{
		EN: "unable to join this promotion as you have an ongoing game promotion",
		VN: "không thể tham gia khuyến mãi này vì bạn có khuyến mãi game đang diễn ra",
		CN: "您有游戏优惠活动正在进行中，无法参加此优惠活动",
	}

	PromotionCompleted = PromotionMessage{
		EN: "you have completed this promotion",
		VN: "bạn đã hoàn thành khuyến mãi này",
		CN: "您已完成此优惠活动",
	}

	PromotionProcessing = PromotionMessage{
		EN: "promotion is in progress",
		VN: "khuyến mãi đang được xử lý",
		CN: "优惠活动正在进行中",
	}

	PromotionQuitted = PromotionMessage{
		EN: "you have quit this promotion",
		VN: "bạn đã thoát khỏi khuyến mãi này",
		CN: "您已退出此优惠活动",
	}

	CannotQuitWithTransaction = PromotionMessage{
		EN: "cannot quit promotion with existing promotion transactions",
		VN: "không thể thoát khỏi khuyến mãi với giao dịch khuyến mãi hiện tại",
		CN: "存在活动交易记录，无法退出优惠活动",
	}

	RegisterPromotionCompleted = PromotionMessage{
		EN: "registration promotion completed",
		VN: "đã hoàn thành khuyến mãi đăng ký",
		CN: "注册优惠活动已完成",
	}

	FirstDepositPromotionCompleted = PromotionMessage{
		EN: "first deposit promotion completed",
		VN: "đã hoàn thành khuyến mãi nạp tiền đầu tiên",
		CN: "首存优惠活动已完成",
	}

	DepositPromotionProcessing = PromotionMessage{
		EN: "deposit promotion in progress",
		VN: "khuyến mãi nạp tiền đang được xử lý",
		CN: "存款优惠活动进行中",
	}
)

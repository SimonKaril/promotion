package promEnum

const (
	SumLuckyWheelPrizeProbability = 10000
)

const (
	LimitedAwardUnknown = 0
	LimitedAwardDaily   = 1
	LimitedAwardWeekly  = 2
	LimitedAwardMonthly = 3
)

// Activity Task I18N Keys
const (
	Unknown = "Unknown"
	// 自研活动
	PromotionTypeDeposit      = "PromotionTypeDeposit"      // 充值
	PromotionTypeFirstDeposit = "PromotionTypeFirstDeposit" // 首存
	PromotionTypeRegister     = "PromotionTypeRegister"     // 注册
	PromotionTypeInvite       = "PromotionTypeInvite"       // 邀请
	PromotionTypeLuckyWheel   = "PromotionTypeLuckyWheel"   // 转盘
	PromotionTypeExternal     = "PromotionTypeExternal"     // 外部活动
	PromotionTypeSignIn       = "PromotionTypeSignIn"       // 签到
	PromotionTypeBulkRewards  = "PromotionTypeBulkRewards"  //批量奖励

	// 外包活动大类
	ActivityTypeInterestTreasure    = "ActivityTypeInterestTreasure"    // 0 利息宝
	ActivityTypeNewUserTasks        = "ActivityTypeNewUserTasks"        // 1 新手任务
	ActivityTypeDailyTasks          = "ActivityTypeDailyTasks"          // 2 每日任务
	ActivityTypeWeeklyTasks         = "ActivityTypeWeeklyTasks"         // 3 每周任务
	ActivityTypeMysteriousCharacter = "ActivityTypeMysteriousCharacter" // 4 神秘人物
	ActivityTypeTreasureChestTasks  = "ActivityTypeTreasureChestTasks"  // 5 宝箱任务

	// 外包活动 条件类（0–99）
	ActivityTaskCumulativeDeposit   = "ActivityTaskCumulativeDeposit"   // 0  累计充值
	ActivityTaskSingleDeposit       = "ActivityTaskSingleDeposit"       // 1  单笔充值
	ActivityTaskCumulativeValidBets = "ActivityTaskCumulativeValidBets" // 2  累计有效投注
	ActivityTaskSingleRoundValidBet = "ActivityTaskSingleRoundValidBet" // 3  单局有效投注
	ActivityTaskSingleRoundProfit   = "ActivityTaskSingleRoundProfit"   // 4  单局盈利
	ActivityTaskSingleRoundLoss     = "ActivityTaskSingleRoundLoss"     // 5  单局亏损
	ActivityTaskCumulativeProfit    = "ActivityTaskCumulativeProfit"    // 6  累计盈利
	ActivityTaskCumulativeLoss      = "ActivityTaskCumulativeLoss"      // 7  累计亏损
	ActivityTaskInviteFriends       = "ActivityTaskInviteFriends"       // 8  邀请好友
	ActivityTaskMysteryGrandPrize   = "ActivityTaskMysteryGrandPrize"   // 99 神秘大奖

	// 外包活动 行为 / 任务类（100+）
	ActivityTaskRegisterAccount           = "ActivityTaskRegisterAccount"           // 100 注册账号
	ActivityTaskRegisterAndFirstDeposit   = "ActivityTaskRegisterAndFirstDeposit"   // 101 注册首存
	ActivityTaskFirstAppInstallAndLogin   = "ActivityTaskFirstAppInstallAndLogin"   // 102 首次下载安装并登录APP
	ActivityTaskFirstBindBankCard         = "ActivityTaskFirstBindBankCard"         // 103 首次绑定银行卡
	ActivityTaskFirstBindCrypto           = "ActivityTaskFirstBindCrypto"           // 104 首次绑定数字货币
	ActivityTaskAddWithdrawalAccount      = "ActivityTaskAddWithdrawalAccount"      // 105 添加提现账户
	ActivityTaskSetWithdrawalPassword     = "ActivityTaskSetWithdrawalPassword"     // 106 设置取款密码
	ActivityTaskFirstWithdrawal           = "ActivityTaskFirstWithdrawal"           // 107 首次提现
	ActivityTaskSetBirthday               = "ActivityTaskSetBirthday"               // 108 设置生日
	ActivityTaskSetAvatar                 = "ActivityTaskSetAvatar"                 // 109 设置头像
	ActivityTaskSetSecurityQuestions      = "ActivityTaskSetSecurityQuestions"      // 110 设置密保
	ActivityTaskSaveDesktopShortcut       = "ActivityTaskSaveDesktopShortcut"       // 111 保存桌面快捷方式
	ActivityTaskSetGoogleAuthenticator    = "ActivityTaskSetGoogleAuthenticator"    // 112 设置Google验证器
	ActivityTaskAddSocialMediaAccount     = "ActivityTaskAddSocialMediaAccount"     // 113 添加任意社交账号
	ActivityTaskSMSVerification           = "ActivityTaskSMSVerification"           // 114 短信验证
	ActivityTaskEmailVerification         = "ActivityTaskEmailVerification"         // 115 邮箱验证
	ActivityTaskBindThirdPartyQuickLogin  = "ActivityTaskBindThirdPartyQuickLogin"  // 116 绑定第三方快捷登录
	ActivityTaskFirstBindThirdPartyWallet = "ActivityTaskFirstBindThirdPartyWallet" // 117 首次绑定三方钱包
	ActivityTaskSaveWebsiteURL            = "ActivityTaskSaveWebsiteURL"            // 118 保存网址
	ActivityTaskSaveOfficialEmail         = "ActivityTaskSaveOfficialEmail"         // 119 保存官方邮箱
)

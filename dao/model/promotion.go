package model

import (
	"encoding/json"

	"git.168tzi.com/cash/promotion/types/promotion"

	"git.168tzi.com/cash/common/utils"
	"gorm.io/datatypes"
	"gorm.io/plugin/soft_delete"
)

const (
	TableNamePromotionRefer                   = "promotion_refer"
	TableNamePromotionCondition               = "promotion_condition"
	TableNamePromotion                        = "promotion"
	TableNameGameType                         = "promotion_game_type"
	TableNameInvitePromotionCondition         = "invite_promotion_condition"
	TableNameInvitePromotionCustom            = "invite_promotion_custom"
	TableNamePromotionConditionCurrency       = "promotion_condition_currency"
	TableNameInvitePromotionConditionCurrency = "invite_promotion_condition_currency"
	TableNameInvitePromotionCustomCurrency    = "invite_promotion_custom_currency"
	TableNameUserJoinRecord                   = "user_join_record"
	TableNameUserSpinTimesRecord              = "user_spin_times_record"
	TableNameUserSpinTimesRecordDetail        = "user_spin_times_record_detail"
	TableNameUserAmountFlow                   = "user_amount_flow"
	TableNameUserAutoSpinRecord               = "user_auto_spin_record"
	TableNameUserMetaData                     = "user_meta_data"
	TableNameUserSignInReward                 = "user_sign_in_reward"
	TableNameUserSignInRecord                 = "user_sign_in_record"
)

type AutoTimeStamp struct {
	CreateTime int64                 `gorm:"autoCreateTime:milli;<-:create"`
	UpdateTime int64                 `gorm:"autoUpdateTime:milli"`
	DeleteTime soft_delete.DeletedAt `gorm:"softDelete:milli"`
}

type LocalizedContent struct {
	Title       string
	ImageLink   string
	Description string
}

type PromotionExtra struct {
	Contents map[string]LocalizedContent
}

type Promotion struct {
	Id        int64 `gorm:"primary_key"`
	CompanyId int64 `gorm:"<-:create"` // 活动由哪家公司创建
	// Key 与具体活动表一一对应，如：1-充值送，对应DepositPromotion
	Key                  int32                       // 活动类型 1-充值送
	EventStart           int64                       // 活动开启时间，毫秒时间戳
	EventEnd             int64                       // 活动结束时间，毫秒时间戳
	MemberCreateStart    int64                       // 会员创建开始时间，毫秒时间戳
	MemberCreateEnd      int64                       // 会员创建结束时间，毫秒时间戳
	CurrencyCode         datatypes.JSONSlice[string] // 币种
	TypeList             datatypes.JSONSlice[int32]  // 活动类别 1-限时活动 2-新人福利 3-日常 99-其他
	BankTypeList         datatypes.JSONSlice[string] // 银行类型列表
	Sort                 int32                       // 排序，数字越大会排在活动页面越靠前的位置
	DailyPromotionLimit  datatypes.JSON              // 单日发放优惠金额上限
	ImageLink            string                      // 活动图片链接
	Title                string                      // 活动标题
	Description          string                      // 活动内容
	Disabled             bool
	Mode                 promotion.PromotionMode     // 活动形式 1.现金活动 2.游戏活动
	Join                 promotion.PromotionJoinType // 参与方式 1.默认参与 2.主动参与
	RequireEveryCurrency bool                        // 首充送的 单货币/多货币 完成条件配置
	AutoLottery          bool                        // 转盘送的 自动抽奖
	MemberType           int64                       // 用户类型，用户类型的位掩码，直属会员是1-->1<<1，代理会员是2-->1<<2，全部则是相加

	ShowSwitch bool // 是否显示开关

	Extra datatypes.JSONType[PromotionExtra]

	AutoTimeStamp

	GameTypeList []GameType // 优惠金额只能用于玩指定的游戏种类
}

func (p Promotion) GetPromotion() *Promotion {
	return &p
}

func (p *Promotion) GetDailyPromotionLimitMap() map[string]int64 {
	if p.DailyPromotionLimit == nil {
		return nil
	}
	result := make(map[string]int64)
	err := json.Unmarshal(p.DailyPromotionLimit, &result)
	if err != nil {
		return nil
	}
	return result
}

func (p *Promotion) TableName() string {
	return TableNamePromotion
}

type GameTypeExtra struct{}

type GameType struct {
	Id          int64  `gorm:"primary_key"`
	PromotionId int64  `gorm:"<-:create"`
	CategoryKey string // 游戏大类key
	GameTypeKey string // 游戏子类key
	Extra       datatypes.JSONType[GameTypeExtra]

	AutoTimeStamp
}

func (d *GameType) TableName() string {
	return TableNameGameType
}

type PromotionRefer struct {
	Id          int64 `gorm:"primary_key"`
	PromotionId int64 `gorm:"<-:create"`

	AutoTimeStamp
}

func (d *PromotionRefer) TableName() string {
	return TableNamePromotionRefer
}

func (p *Promotion) SliceFieldDistinct(origin, updated *Promotion) {
	origin.TypeList, updated.TypeList, _ = utils.EnsureDistinctIndices(origin.TypeList, updated.TypeList)
	origin.CurrencyCode, updated.CurrencyCode, _ = utils.EnsureDistinctIndices(origin.CurrencyCode, updated.CurrencyCode)
}

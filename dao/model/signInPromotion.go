package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type SignInPromotionExtra struct {
	ShowOnHome               bool  //是否显示在首页
	SignInPeriod             int32 //签到周期
	ManualSignIn             bool  //手动签到
	AvailableReceiptDayLimit int32 //优惠金有效领取天数
}

type SignInPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[SignInPromotionExtra]

	AutoTimeStamp

	Promotion                    Promotion                  `gorm:"constraint:OnUpdate:CASCADE"`
	SignInPromotionConditionList []SignInPromotionCondition `gorm:"foreignkey:PromotionReferId;constraint:OnUpdate:CASCADE"`
}

func (d *SignInPromotion) TableName() string {
	return TableNamePromotionRefer
}

type SignInPromotionConditionExtra struct{}

type SignInPromotionCondition struct {
	Id                                   int64                     `gorm:"primary_key"`
	PromotionReferId                     int64                     `gorm:"<-:create"`
	TotalAmountRequireDateRangeLimit     int32                     // 完成条件天数限制
	PromotionRequireAmountFlowMultiplier decimal.Decimal           // 优惠金额流水倍数
	CurrencyAmountInfoList               []SignInConditionCurrency `gorm:"foreignkey:ConditionId;constraint:OnUpdate:CASCADE"`
	Extra                                datatypes.JSONType[SignInPromotionConditionExtra]

	AutoTimeStamp
}

func (d *SignInPromotionCondition) TableName() string {
	return TableNamePromotionCondition
}

type SignInConditionCurrencyExtra struct {
	PromotionRequireAmountFlowMultiplier string `json:"promotionRequireAmountFlowMultiplier"` // 优惠金额流水倍数
}

type SignInConditionCurrency struct {
	Id                     int64 `gorm:"primary_key"`
	ConditionId            int64 `gorm:"<-:create"`
	Currency               string
	TotalAmountRequire     decimal.Decimal // 单日累计充值
	AmountRequire          decimal.Decimal // 单日单笔充值
	TotalFlowAmountRequire decimal.Decimal // 单日累计有效投注
	PromotionStable        decimal.Decimal // 固定优惠
	Extra                  datatypes.JSONType[SignInConditionCurrencyExtra]

	AutoTimeStamp
}

func (SignInConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

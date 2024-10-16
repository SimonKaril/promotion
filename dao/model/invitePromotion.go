package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type InvitePromotionExtra struct{}

type InvitePromotion struct {
	Id          int64 `gorm:"primary_key"`
	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[InvitePromotionExtra]

	AutoTimeStamp

	Promotion                        Promotion
	InvitePromotionCustom            InvitePromotionCustom      `gorm:"foreignkey:PromotionReferId"`
	InvitationPromotionConditionList []InvitePromotionCondition `gorm:"foreignkey:PromotionReferId"`
}

func (InvitePromotion) TableName() string {
	return TableNamePromotionRefer
}

type InvitePromotionConditionExtra struct{}
type InvitePromotionCondition struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`

	MinInvitees int32 `gorm:"<-:create"` // 最少推荐注册人数
	MaxInvitees int32 `gorm:"<-:create"` // 最大推荐注册人数
	//DepositAmountThreshold               decimal.Decimal `gorm:"<-:create"` // 累计充值满xxx （每位）
	//BetAmountThreshold                   decimal.Decimal `gorm:"<-:create"` // 累计下注满xxx （每位）
	//RewardAmountPerInvitee               decimal.Decimal `gorm:"<-:create"` // 活动优惠金（每位）
	PromotionRequireAmountFlowMultiplier decimal.Decimal           `gorm:"<-:create"` // 活动优惠金流水倍数
	CurrencyAmountInfoList               []InviteConditionCurrency `gorm:"foreignkey:InvitePromotionConditionId"`
	Extra                                datatypes.JSONType[InvitePromotionConditionExtra]

	AutoTimeStamp
}

func (InvitePromotionCondition) TableName() string {
	return TableNameInvitePromotionCondition
}

type InvitePromotionCustomExtra struct{}
type InvitePromotionCustom struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`

	ApplicableUserTypes  datatypes.JSONSlice[int32] // 邀请人用户类型 直属会员: 1，代理会员: 2）
	IsInviteePromotionOn bool                       // 被邀请人奖励开关

	InviteePromotionCondition
	Extra datatypes.JSONType[InvitePromotionCustomExtra]

	AutoTimeStamp
}

type InviteePromotionCondition struct {
	DateRangeLimit int32 // 注册后xxx天内
	//DepositAmountThreshold decimal.Decimal `gorm:"<-:create"` //累计充值满xxx
	//BetAmountThreshold     decimal.Decimal `gorm:"<-:create"` //累计下注金额满xxx
	//
	//RewardAmount                         decimal.Decimal `gorm:"<-:create"` // 固定活动优惠金（每位）
	PromotionRequireAmountFlowMultiplier decimal.Decimal                 // 活动优惠金流水倍数
	CurrencyAmountInfoList               []InvitePromotionCustomCurrency `gorm:"foreignkey:InvitePromotionCustomId"`
}

func (InvitePromotionCustom) TableName() string {
	return TableNameInvitePromotionCustom
}

type InviteConditionCurrencyExtra struct{}
type InviteConditionCurrency struct {
	Id                         int64 `gorm:"primary_key"`
	InvitePromotionConditionId int64 `gorm:"<-:create"`
	Currency                   string
	DepositAmountThreshold     decimal.Decimal // 累计充值满xxx （每位）
	BetAmountThreshold         decimal.Decimal // 累计下注满xxx （每位）
	RewardAmountPerInvitee     decimal.Decimal // 活动优惠金（每位）
	Extra                      datatypes.JSONType[InviteConditionCurrencyExtra]

	AutoTimeStamp
}

func (InviteConditionCurrency) TableName() string {
	return TableNameInvitePromotionConditionCurrency
}

type InvitePromotionCustomCurrencyExtra struct{}
type InvitePromotionCustomCurrency struct {
	Id                      int64 `gorm:"primary_key"`
	InvitePromotionCustomId int64 `gorm:"<-:create"`
	Currency                string
	DepositAmountThreshold  decimal.Decimal // 累计充值满xxx （每位）
	BetAmountThreshold      decimal.Decimal // 累计下注满xxx （每位）
	RewardAmount            decimal.Decimal // 活动优惠金（每位）
	Extra                   datatypes.JSONType[InvitePromotionCustomCurrencyExtra]

	AutoTimeStamp
}

func (InvitePromotionCustomCurrency) TableName() string {
	return TableNameInvitePromotionCustomCurrency
}

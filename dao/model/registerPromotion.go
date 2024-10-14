package model

import (
	"github.com/shopspring/decimal"
)

type RegisterPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64 `gorm:"<-:create"`

	AutoTimeStamp

	Promotion                      Promotion
	RegisterPromotionConditionList []RegisterPromotionCondition `gorm:"foreignkey:PromotionReferId"`
}

func (RegisterPromotion) TableName() string {
	return TableNamePromotionRefer
}

type RegisterPromotionCondition struct {
	Id                int64 `gorm:"primary_key"`
	PromotionReferId  int64 `gorm:"<-:create"`
	MemberCreateStart int64 // 会员创建开始时间，毫秒时间戳
	MemberCreateEnd   int64 // 会员创建结束时间，毫秒时间戳
	//PromotionStable                      decimal.Decimal `gorm:"<-:create"` // 固定优惠，注册即送100
	PromotionRequireAmountFlowMultiplier decimal.Decimal `gorm:"<-:create"` // 优惠金额流水倍数

	CurrencyAmountInfoList []RegisterConditionCurrency `gorm:"foreignkey:ConditionId"`

	AutoTimeStamp
}

func (RegisterPromotionCondition) TableName() string {
	return TableNamePromotionCondition
}

type RegisterConditionCurrency struct {
	Id              int64 `gorm:"primary_key"`
	ConditionId     int64 `gorm:"<-:create"`
	Currency        string
	PromotionStable decimal.Decimal // 固定优惠，注册即送100

	AutoTimeStamp
}

func (RegisterConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

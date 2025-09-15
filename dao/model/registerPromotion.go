package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type RegisterPromotionExtra struct{}
type RegisterPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[RegisterPromotionExtra]

	AutoTimeStamp

	Promotion                      Promotion
	RegisterPromotionConditionList []RegisterPromotionCondition `gorm:"foreignkey:PromotionReferId"`
}

func (p RegisterPromotion) GetPromotion() *Promotion {
	return &p.Promotion
}

func (p RegisterPromotion) TableName() string {
	return TableNamePromotionRefer
}

type RegisterPromotionConditionExtra struct{}
type RegisterPromotionCondition struct {
	Id                int64 `gorm:"primary_key"`
	PromotionReferId  int64 `gorm:"<-:create"`
	MemberCreateStart int64 // 会员创建开始时间，毫秒时间戳
	MemberCreateEnd   int64 // 会员创建结束时间，毫秒时间戳
	//PromotionStable                      decimal.Decimal `gorm:"<-:create"` // 固定优惠，注册即送100
	PromotionRequireAmountFlowMultiplier decimal.Decimal // 优惠金额流水倍数
	Extra                                datatypes.JSONType[RegisterPromotionConditionExtra]

	CurrencyAmountInfoList []RegisterConditionCurrency `gorm:"foreignkey:ConditionId"`

	AutoTimeStamp
}

func (RegisterPromotionCondition) TableName() string {
	return TableNamePromotionCondition
}

type RegisterConditionCurrencyExtra struct{}
type RegisterConditionCurrency struct {
	Id              int64 `gorm:"primary_key"`
	ConditionId     int64 `gorm:"<-:create"`
	Currency        string
	PromotionStable decimal.Decimal // 固定优惠，注册即送100
	Extra           datatypes.JSONType[RegisterConditionCurrencyExtra]

	AutoTimeStamp
}

func (RegisterConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

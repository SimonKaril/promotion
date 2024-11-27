package model

import (
	"git.168tzi.com/cash/common/utils"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type FirstDepositPromotionExtra struct{}

type FirstDepositPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId         int64                      `gorm:"<-:create"`
	DepositConfigIdList datatypes.JSONSlice[int64] // 存款方式限制，由depositConfig.id组成

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64

	Extra datatypes.JSONType[FirstDepositPromotionExtra]

	AutoTimeStamp

	Promotion                          Promotion
	FirstDepositPromotionConditionList []FirstDepositPromotionCondition `gorm:"foreignkey:PromotionReferId"`
}

func (FirstDepositPromotion) TableName() string {
	return TableNamePromotionRefer
}

type FirstDepositPromotionConditionExtra struct{}
type FirstDepositPromotionCondition struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`
	//AmountRequire    decimal.Decimal `gorm:"<-:create"` // 充值满xxx即送
	// 比例优惠和固定优惠二选一
	//PromotionStable   decimal.Decimal `gorm:"<-:create"` // 固定优惠，充xxx即送额外100
	PromotionPercent decimal.Decimal // 比例优惠，充xxx即送额外12.5%
	//PromotionMaxLimit decimal.Decimal `gorm:"<-:create"` // 单次触发优惠上限
	// 流水倍数
	RequireEveryCurrency                 bool
	CashRequireAmountFlowMultiplier      decimal.Decimal                 // 本金流水倍数
	PromotionRequireAmountFlowMultiplier decimal.Decimal                 // 优惠金额流水倍数
	CurrencyAmountInfoList               []FirstDepositConditionCurrency `gorm:"foreignkey:ConditionId"`
	Extra                                datatypes.JSONType[FirstDepositPromotionConditionExtra]

	AutoTimeStamp
}

func (FirstDepositPromotionCondition) TableName() string {
	return TableNamePromotionCondition
}

type FirstDepositConditionCurrencyExtra struct{}

type FirstDepositConditionCurrency struct {
	Id                int64 `gorm:"primary_key"`
	ConditionId       int64 `gorm:"<-:create"`
	Currency          string
	AmountRequire     decimal.Decimal // 充值满xxx即送
	PromotionStable   decimal.Decimal // 固定优惠，充xxx即送额外100
	PromotionMaxLimit decimal.Decimal // 单次触发优惠上限
	Extra             datatypes.JSONType[FirstDepositConditionCurrencyExtra]

	AutoTimeStamp
}

func (FirstDepositConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

func (u *FirstDepositPromotion) SliceFieldDistinct(origin, updated *FirstDepositPromotion) {
	origin.DepositConfigIdList, updated.DepositConfigIdList, _ = utils.EnsureDistinctIndices(origin.DepositConfigIdList, updated.DepositConfigIdList)
	(&u.Promotion).SliceFieldDistinct(&origin.Promotion, &updated.Promotion)
}

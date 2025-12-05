package model

import (
	"git.168tzi.com/cash/common/utils"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type DepositPromotionExtra struct {
	LimitAmountFlow bool // 最大流水限制
}

type DepositPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId         int64                      `gorm:"<-:create"`
	DepositConfigIdList datatypes.JSONSlice[int64] // 存款方式限制，由depositConfig.id组成

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[DepositPromotionExtra]

	AutoTimeStamp

	Promotion                     Promotion                   `gorm:"constraint:OnUpdate:CASCADE"`
	DepositPromotionConditionList []DepositPromotionCondition `gorm:"foreignkey:PromotionReferId;constraint:OnUpdate:CASCADE"`
}

func (d *DepositPromotion) TableName() string {
	return TableNamePromotionRefer
}

type DepositPromotionConditionExtra struct{}

type DepositPromotionCondition struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`
	// 充值满和单笔充值二选一
	TotalAmountRequireDateRangeLimit int32 // 充值满的天数限制，五天内充满xxx即送
	//TotalAmountRequire               decimal.Decimal `gorm:"<-:create"` // 充值满xxx即送
	//AmountRequire                    decimal.Decimal `gorm:"<-:create"` // 单笔充值满xxx即送
	// 比例优惠和固定优惠二选一
	//PromotionStable   decimal.Decimal `gorm:"<-:create"` // 固定优惠，充xxx即送额外100
	PromotionPercent decimal.Decimal // 比例优惠，充xxx即送额外12.5%
	//PromotionMaxLimit decimal.Decimal `gorm:"<-:create"` // 单次触发优惠上限
	// 流水倍数
	CashRequireAmountFlowMultiplier      decimal.Decimal // 本金流水倍数
	PromotionRequireAmountFlowMultiplier decimal.Decimal // 优惠金额流水倍数
	// 优惠次数的时间范围以自然周期（天/周/月）为准，并且以活动开始时间为起始计算点
	// 举例，如果周六开启的活动，则直到下周六为止，视为一周
	// 充值满xxx送xxx的优惠，在一周内可以触发x次
	PromotionDateRangeLimit int32 // 享受优惠次数的时间范围，单位为天
	PromotionTimesLimit     int32 // 享受优惠次数

	CurrencyAmountInfoList []DepositConditionCurrency `gorm:"foreignkey:ConditionId;constraint:OnUpdate:CASCADE"`
	Extra                  datatypes.JSONType[DepositPromotionConditionExtra]

	AutoTimeStamp
}

func (d *DepositPromotionCondition) TableName() string {
	return TableNamePromotionCondition
}

type DepositConditionCurrencyExtra struct{}

type DepositConditionCurrency struct {
	Id                 int64 `gorm:"primary_key"`
	ConditionId        int64 `gorm:"<-:create"`
	Currency           string
	TotalAmountRequire decimal.Decimal // 充值满xxx即送
	AmountRequire      decimal.Decimal // 单笔充值满xxx即送
	PromotionStable    decimal.Decimal // 固定优惠，充xxx即送额外100
	PromotionMaxLimit  decimal.Decimal // 单次触发优惠上限
	Extra              datatypes.JSONType[DepositConditionCurrencyExtra]

	AutoTimeStamp
}

func (DepositConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

func (u *DepositPromotion) SliceFieldDistinct(origin, updated *DepositPromotion) {
	origin.DepositConfigIdList, updated.DepositConfigIdList, _ = utils.EnsureDistinctIndices(origin.DepositConfigIdList, updated.DepositConfigIdList)
	(&u.Promotion).SliceFieldDistinct(&origin.Promotion, &updated.Promotion)
}

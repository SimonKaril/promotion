package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

const TableNameLuckyWheelPrize = "lucky_wheel_prize"

type LuckyWheelPromotionExtra struct{}
type LuckyWheelPromotion struct {
	Id          int64 `gorm:"primary_key"`
	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[LuckyWheelPromotionExtra]

	AutoTimeStamp

	Promotion               Promotion
	LuckyWheelPrizeList     []LuckyWheelPrize     `gorm:"foreignkey:PromotionReferId"`
	LuckyWheelConditionList []LuckyWheelCondition `gorm:"foreignkey:PromotionReferId"`
}

func (LuckyWheelPromotion) TableName() string {
	return TableNamePromotionRefer
}

type LuckyWheelConditionExtra struct{}
type LuckyWheelCondition struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`
	//TotalAmountRequire     decimal.Decimal `gorm:"<-:create"`
	//TotalFlowAmountRequire decimal.Decimal `gorm:"<-:create"`
	PromotionTimesLimit int32
	Extra               datatypes.JSONType[LuckyWheelConditionExtra]

	CurrencyAmountInfo LuckyWheelConditionCurrency `gorm:"foreignkey:ConditionId"` // 转盘活动不支持多货币
	AutoTimeStamp
}

func (LuckyWheelCondition) TableName() string {
	return TableNamePromotionCondition
}

type LuckyWheelConditionCurrencyExtra struct{}
type LuckyWheelConditionCurrency struct {
	Id                     int64 `gorm:"primary_key"`
	ConditionId            int64 `gorm:"<-:create"`
	Currency               string
	TotalAmountRequire     decimal.Decimal
	TotalFlowAmountRequire decimal.Decimal
	Extra                  datatypes.JSONType[LuckyWheelConditionCurrencyExtra]
	AutoTimeStamp
}

func (LuckyWheelConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

type LuckyWheelPrizeExtra struct{}

// LuckyWheelPrize 幸运转盘奖品表
type LuckyWheelPrize struct {
	Id                                   int64                                    `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	PromotionReferId                     int64                                    `gorm:"column:promotion_refer_id;not null;comment:活动id;<-:create" json:"promotion_refer_id"` // 活动id
	Bonus                                int64                                    `gorm:"column:bonus;not null;default:0;comment:奖金" json:"bonus"`                             // 奖金
	AmountLimit                          int64                                    `gorm:"column:amount_limit;not null;default:0;comment:奖励上限" json:"amount_limit"`
	AmountAwarded                        int64                                    `gorm:"column:amount_awarded;not null;default:0;comment:已发放奖励" json:"amount_awarded"`
	Probability                          int32                                    `gorm:"column:probability;not null;comment:概率" json:"probability"`                                                                    // 概率
	PromotionRequireAmountFlowMultiplier decimal.Decimal                          `gorm:"column:promotion_require_amount_flow_multiplier;not null;comment:活动要求的流水金额乘数" json:"promotion_require_amount_flow_multiplier"` // 活动要求的流水金额乘数
	CreateTime                           int64                                    `gorm:"column:create_time;not null;autoCreateTime:milli" json:"create_time"`
	UpdateTime                           int64                                    `gorm:"column:update_time;not null;autoUpdateTime:milli" json:"update_time"`
	Extra                                datatypes.JSONType[LuckyWheelPrizeExtra] `gorm:"column:extra;comment:额外信息" json:"extra"`
}

// TableName LuckyWheelPrize's table name
func (*LuckyWheelPrize) TableName() string {
	return TableNameLuckyWheelPrize
}

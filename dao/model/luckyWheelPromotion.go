package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

const TableNameLuckyWheelPrize = "lucky_wheel_prize"

type LuckyWheelPromotionExtra struct {
	DrawEndTime int64
}
type LuckyWheelPromotion struct {
	Id          int64 `gorm:"primary_key"`
	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[LuckyWheelPromotionExtra]

	AutoTimeStamp

	Promotion               Promotion             // todo:新增抽奖结束时间，C端轮盘展示以活动开始时间-抽奖结束时间为准，需要在此表中新增抽奖结束字段，以及更改前后端的相应协议
	LuckyWheelPrizeList     []LuckyWheelPrize     `gorm:"foreignkey:PromotionReferId"` //通过currency分组，对应每个币种的奖金
	LuckyWheelConditionList []LuckyWheelCondition `gorm:"foreignkey:PromotionReferId"` //不通过currency分组
}

func (LuckyWheelPromotion) TableName() string {
	return TableNamePromotionRefer
}

type LuckyWheelConditionExtra struct {
	Currency          string // 币种
	LimitedAward      bool   // 是否开启限制抽奖
	DailyTimesLimit   int32  // 每日限制抽奖次数
	WeeklyTimesLimit  int32  // 每周限制抽奖次数
	MonthlyTimesLimit int32  // 每月限制抽奖次数
}

type LuckyWheelCondition struct {
	Id               int64 `gorm:"primary_key"`
	PromotionReferId int64 `gorm:"<-:create"`
	//TotalAmountRequire     decimal.Decimal `gorm:"<-:create"`
	//TotalFlowAmountRequire decimal.Decimal `gorm:"<-:create"`
	//PromotionTimesLimit int32
	Extra datatypes.JSONType[LuckyWheelConditionExtra] //？在这里加上限制中奖开关 每个账号中奖天/周/月次数限制

	CurrencyAmountInfo []LuckyWheelConditionCurrency `gorm:"foreignkey:ConditionId"` //通过currency分组，每个币种的抽奖次数条件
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
	AmountRequire          decimal.Decimal // 单笔充值额
	TotalAmountRequire     decimal.Decimal // 总充值金额
	TotalFlowAmountRequire decimal.Decimal // 流水要求
	PromotionStable        decimal.Decimal // 抽奖次数
	Extra                  datatypes.JSONType[LuckyWheelConditionCurrencyExtra]
	AutoTimeStamp
}

func (LuckyWheelConditionCurrency) TableName() string {
	return TableNamePromotionConditionCurrency
}

type LuckyWheelPrizeExtra struct{}

// LuckyWheelPrize 幸运转盘奖品表
type LuckyWheelPrize struct {
	Id               int64 `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	PromotionReferId int64 `gorm:"column:promotion_refer_id;not null;comment:活动id;<-:create" json:"promotion_refer_id"` // 活动id
	//通过currency来区分属于哪个币种的奖励列表
	Currency                             string                                   `gorm:"column:currency;not null;comment:币种;" json:"currency"`                    // 币种
	Bonus                                int64                                    `gorm:"column:bonus;not null;default:0;comment:奖金" json:"bonus"`                 // 奖金
	AmountLimit                          int64                                    `gorm:"column:amount_limit;not null;default:0;comment:奖励上限" json:"amount_limit"` // todo:去掉金额限制，增加发放次数限制。此字段默认零值即可，额外新增次数限制字段，已发放次数字段
	TimesLimit                           int32                                    `gorm:"column:times_limit;not null;default:0;comment:发放次数限制" json:"times_limit"` // 发放次数限制
	AmountAwarded                        int64                                    `gorm:"column:amount_awarded;not null;default:0;comment:已发放奖励" json:"amount_awarded"`
	TimesAwarded                         int32                                    `gorm:"column:times_awarded;not null;default:0;comment:已发放次数" json:"times_awarded"`                                                   // 已发放次数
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

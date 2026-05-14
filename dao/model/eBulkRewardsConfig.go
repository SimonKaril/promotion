package model

import (
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

const (
	TableNameEBulkRewardsConfig        = "promotion_ebulk_rewards_config"
	TableNameEBulkRewardsConfigNumbers = "promotion_ebulk_rewards_config_numbers"
)

// EBulkRewardsConfig 批量奖励任务配置
type EBulkRewardsConfig struct {
	Id uint64 `gorm:"primaryKey;autoIncrement"`

	PromotionId int64 `gorm:"<-:create;uniqueIndex:uniq_promotion"`
	CompanyId   int64

	CreateBy          string `gorm:"size:127"` // 创建人
	UpdateBy          string `gorm:"size:127"` // 更新人
	CreateById        int64  // 创建人id
	UpdateById        int64  // 更新人id
	CronTime          string
	Status            promotion.BulkRewardsStatus            // 状态 1 草稿 2正常状态 3终止状态
	DistributionGroup promotion.BulkRewardsDistributionGroup // 发放人群: 0全部, 1指定, 2按会员银行类型
	DistributionMode  promotion.BulkRewardsDistributionMode  // 发放模式: 0固定模式, 1随机模式
	CollectionMode    promotion.BulkRewardsCollectionMode    // 领取模式: 0上线发送, 1定时任务发送

	SiteMessage       string                            `gorm:"size:500"` // 站内信内容
	SiteMessageSwitch int8                              // 站内信开关 0关闭，1开启，默认关闭
	Currency          string                            `gorm:"size:10"`   // 币种
	Award             datatypes.JSONType[[]AwardConfig] `gorm:"type:json"` // 奖励配置详情(VIP列表、金额范围、流水倍数等)

	Promotion Promotion                   `gorm:"foreignKey:PromotionId;references:Id"`
	Numbers   []EBulkRewardsConfigNumbers `gorm:"foreignKey:PromotionId;references:PromotionId"`
}

type AwardConfig struct {
	VipList         []int           `json:"vipList"`         // VIP等级列表
	FixedAmount     decimal.Decimal `json:"fixedAmount"`     // 固定金额 (shopspring/decimal 支持自动解析 JSON 字符串/数字)
	MinRandomAmount decimal.Decimal `json:"minRandomAmount"` // 最小随机金额
	MaxRandomAmount decimal.Decimal `json:"maxRandomAmount"` // 最大随机金额
	FlowRate        decimal.Decimal `json:"flowRate"`        // 流水倍数
	BankTypeList    []string        `json:"bankTypeList"`    // 银行类型列表
	BankTypeListId  []int64         `json:"bankTypeListId"`  // 银行类型列表
	Url             string          `json:"url"`             // 文件上传excel地址
}

type EBulkRewardsAwardConfigNumber struct {
	Vip        int             `json:"vip"`      // 领取时的vip等级
	Amount     decimal.Decimal `json:"amount"`   // 领取金额
	FlowRate   decimal.Decimal `json:"flowRate"` // 流水倍数
	BankType   string          `json:"bankType"` // 领取时的银行类型
	VipId      int64           `json:"vipId"`
	BankTypeId int64           `json:"bankTypeId"`
}

func (*EBulkRewardsConfig) TableName() string {
	return TableNameEBulkRewardsConfig
}

// EBulkRewardsConfigNumbers 指定会员配置关联表 (user_id + promotion_id 唯一)
type EBulkRewardsConfigNumbers struct {
	Id          uint64 `gorm:"primaryKey;autoIncrement"`
	PromotionId int64  `gorm:"<-:create;uniqueIndex:uniq_user_promotion"`
	UserId      int64  `gorm:"<-:create;uniqueIndex:uniq_user_promotion"`
	Subscript   int32
	AgentId     int64 // 会员上级id
	CompanyId   int64 `gorm:"<-:create"`
	CreatedAt   int64 `gorm:"<-:create"`
}

func (*EBulkRewardsConfigNumbers) TableName() string {
	return TableNameEBulkRewardsConfigNumbers
}

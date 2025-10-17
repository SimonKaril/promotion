package model

import "gorm.io/datatypes"

type UserSignInRewardExtra struct {
	ConditionCurrency                SignInConditionCurrency
	TotalAmountRequireDateRangeLimit int32
}
type UserSignInReward struct {
	ID                  int64                                     `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`                // 主键
	TransactionID       string                                    `gorm:"column:transaction_id;size:128;not null" json:"transactionId"`     // 订单号
	UserID              int64                                     `gorm:"column:user_id;not null;default:0" json:"userId"`                  // 用户id
	Currency            string                                    `gorm:"column:currency;size:16;not null" json:"currency"`                 // 币种
	CompanyID           int64                                     `gorm:"column:company_id;not null" json:"companyId"`                      // 公司ID
	PromotionID         int64                                     `gorm:"column:promotion_id;not null" json:"promotionId"`                  // 活动ID
	PromotionTitle      string                                    `gorm:"column:promotion_title;size:128;not null" json:"promotionTitle"`   // 活动标题
	Source              int8                                      `gorm:"column:source;not null" json:"source"`                             // 活动来源
	Key                 int8                                      `gorm:"column:key;not null" json:"key"`                                   // 活动类型
	WaitCollectTime     int64                                     `gorm:"column:wait_collect_time;not null" json:"waitCollectTime"`         // 等待领取时间
	ExpireTime          int64                                     `gorm:"column:expire_time;not null" json:"expireTime"`                    // 过期时间
	CollectedTime       int64                                     `gorm:"column:collected_time;not null" json:"collectedTime"`              // 领取时间
	AwardStatus         int8                                      `gorm:"column:award_status;not null" json:"awardStatus"`                  // 领取状态1已领取 2已取消 3待领取 4已过期
	Remark              string                                    `gorm:"column:remark;size:128" json:"remark,omitempty"`                   // 备注
	CreatorID           int64                                     `gorm:"column:creator_id;not null" json:"creatorId"`                      // 创建人
	UpdaterID           int64                                     `gorm:"column:updater_id;not null" json:"updaterId"`                      // 操作人
	ProcessTime         int64                                     `gorm:"column:process_time;not null" json:"processTime"`                  // 处理时间
	ConditionID         int64                                     `gorm:"column:condition_id;not null" json:"conditionId"`                  // 优惠条件Id
	ConditionCurrencyID int64                                     `gorm:"column:condition_currency_id;not null" json:"conditionCurrencyId"` // 币种优惠条件Id
	Extra               datatypes.JSONType[UserSignInRewardExtra] `gorm:"column:extra;type:json" json:"extra"`                              // 扩展字段
	// 扩展字段 存放优惠条件快照
	CreateTime int64 `gorm:"autoCreateTime:milli;<-:create" json:"createTime"` // 创建时间
	UpdateTime int64 `gorm:"autoUpdateTime:milli" json:"updateTime"`           // 修改时间
}

// TableName UserSignInReward's table name
func (*UserSignInReward) TableName() string {
	return TableNameUserSignInReward
}

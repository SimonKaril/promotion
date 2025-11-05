package model

import "gorm.io/datatypes"

type UserSignInRecordExtra struct {
	CurrencyConditionIds []int64
}
type UserSignInRecord struct {
	ID             int64                                     `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`      // 主键
	UserID         int64                                     `gorm:"column:user_id;not null;default:0" json:"userId"`        // 用户id
	CompanyID      int64                                     `gorm:"column:company_id;not null" json:"companyId"`            // 公司ID
	PromotionID    int64                                     `gorm:"column:promotion_id;not null" json:"promotionId"`        // 活动ID
	SignDays       int64                                     `gorm:"column:sign_days;not null" json:"sign_days"`             // 一共签到了几天
	AwardGenerated int8                                      `gorm:"column:award_generated;not null" json:"award_generated"` // 该周期奖励是否经过定时任务检测，0未经过 1已经过 2生成奖励'
	Extra          datatypes.JSONType[UserSignInRecordExtra] `gorm:"column:extra;type:json" json:"extra"`                    // 扩展字段
	CreateTime     int64                                     `gorm:"autoCreateTime:milli;<-:create" json:"createTime"`       // 创建时间
	UpdateTime     int64                                     `gorm:"autoUpdateTime:milli"`                                   // 修改时间
}

// TableName UserSignInRecord's table name
func (*UserSignInRecord) TableName() string {
	return TableNameUserSignInRecord
}

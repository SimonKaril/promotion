package model

import "gorm.io/datatypes"

const TableNameUserSpins = "user_spins"

type UserSpinsExtra struct{}

// UserSpins 用户已使用抽奖次数
type UserSpins struct {
	Id          int64 `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	UserId      int64 `gorm:"column:user_id;not null;comment:用户id;<-:create" json:"user_id"`           // 用户id
	PromotionId int64 `gorm:"column:promotion_id;not null;comment:活动id;<-:create" json:"promotion_id"` // 活动id
	Bonus       int64 `gorm:"column:bonus;not null;comment:实际奖励金" json:"bonus"`                     // 实际抽中奖励金
	PrizeId     int64 `gorm:"column:prize_id;not null;comment:奖品id" json:"prize_id"`                   // 奖品id
	Extra       datatypes.JSONType[UserSpinsExtra]
	CreateTime  int64 `gorm:"column:create_time;not null;autoCreateTime:milli" json:"create_time"` // 创建时间统一为UTC时区的0点
}

// TableName UserSpins's table name
func (*UserSpins) TableName() string {
	return TableNameUserSpins
}

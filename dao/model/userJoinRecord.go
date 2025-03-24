package model

import "gorm.io/datatypes"

type UserJoinRecordExtra struct{}
type UserJoinRecord struct {
	Id                 int64 `gorm:"primary_key"`
	UserId             int64 `gorm:"<-:create"`
	PromotionId        int64 `gorm:"<-:create"`
	JoinTime           int64 `gorm:"autoCreateTime:milli;<-:create"` // 参加活动时间
	QuitTime           int64 // 退出活动时间
	CompleteTime       int64 // 完成活动时间
	WithdrawAmountFlow int64 `gorm:"<-:create"` //参加活动的时候提款要求流水的负数
	UpdateTime         int64 `gorm:"autoUpdateTime:milli"`
	Extra              datatypes.JSONType[UserJoinRecordExtra]
	Promotion          *Promotion `gorm:"<-:false"`
}

func (UserJoinRecord) TableName() string {
	return TableNameUserJoinRecord
}

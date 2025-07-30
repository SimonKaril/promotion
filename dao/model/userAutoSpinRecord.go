package model

import "gorm.io/datatypes"

type UserAutoSpinRecordExtra struct {
}
type UserAutoSpinRecord struct {
	Id          int64 `gorm:"primary_key"`
	UserId      int64 `gorm:"<-:create"`
	PromotionId int64
	Currency    string
	PrizeId     int64
	Bonus       int64
	Extra       datatypes.JSONType[UserAutoSpinRecordExtra]
	AutoTimeStamp
}

func (UserAutoSpinRecord) TableName() string {
	return TableNameUserAutoSpinRecord
}

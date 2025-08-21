package model

import (
	"gorm.io/datatypes"
	"time"
)

type UserSpinTimesRecordExtra struct{}
type UserSpinTimesRecord struct {
	Id                  int64 `gorm:"primary_key"`
	UserId              int64 `gorm:"<-:create"`
	PromotionId         int64
	Currency            string
	LastDayResidueTimes int32
	SystemGiftTimes     int32
	ManualGiftTimes     int32
	UsedTimes           int32
	ResidueTimes        int32
	CreateDate          time.Time
	Extra               datatypes.JSONType[UserSpinTimesRecordExtra]
	AutoTimeStamp
}

func (UserSpinTimesRecord) TableName() string {
	return TableNameUserSpinTimesRecord
}

package model

import "gorm.io/datatypes"

type UserSpinTimesDetailRecordExtra struct {
	Remark string
}
type UserSpinTimesDetailRecord struct {
	Id                  int64 `gorm:"primary_key"`
	UserId              int64 `gorm:"<-:create"`
	PromotionId         int64
	Currency            string
	ConditionId         int64
	ConditionCurrencyId int64
	PrizeId             int64
	Times               int32
	OperationType       int32
	Extra               datatypes.JSONType[UserSpinTimesDetailRecordExtra]
	AutoTimeStamp
}

func (UserSpinTimesDetailRecord) TableName() string {
	return TableNameUserSpinTimesDetailRecord
}

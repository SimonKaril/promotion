package model

import "gorm.io/datatypes"

type UserSpinTimesRecordDetailExtra struct {
	Remark string
}
type UserSpinTimesRecordDetail struct {
	Id                  int64 `gorm:"primary_key"`
	UserId              int64 `gorm:"<-:create"`
	PromotionId         int64
	Currency            string
	ConditionId         int64
	ConditionCurrencyId int64
	PrizeId             int64
	Times               int32
	OperationType       int32
	Extra               datatypes.JSONType[UserSpinTimesRecordDetailExtra]
	AutoTimeStamp
}

func (UserSpinTimesRecordDetail) TableName() string {
	return TableNameUserSpinTimesRecordDetail
}

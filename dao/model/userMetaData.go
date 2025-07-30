package model

import "gorm.io/datatypes"

type UserMetaDataExtra struct {
}
type UserMetaData struct {
	Id    int64 `gorm:"primary_key"`
	Key   string
	Value string
	Extra datatypes.JSONType[UserMetaDataExtra]
	AutoTimeStamp
}

func (UserMetaData) TableName() string {
	return TableNameUserMetaData
}

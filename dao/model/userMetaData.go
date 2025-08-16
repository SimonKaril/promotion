package model

import (
	"gorm.io/datatypes"
	"time"
)

type UserMetaDataExtra struct {
}
type UserMetaData struct {
	Id         int64 `gorm:"primary_key"`
	Key        string
	Value      string
	createTime time.Time
	Extra      datatypes.JSONType[UserMetaDataExtra]
}

func (UserMetaData) TableName() string {
	return TableNameUserMetaData
}

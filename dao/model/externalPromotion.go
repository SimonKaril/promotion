package model

import (
	"gorm.io/datatypes"
)

type ExternalPromotionExtra struct {
	RedirectUrlA string `json:"redirectUrlA"`
	RedirectUrlB string `json:"redirectUrlB"`
	UniqueCode   string `json:"uniqueCode"`
}

type ExternalPromotion struct {
	Id int64 `gorm:"primary_key"`

	PromotionId int64 `gorm:"<-:create"`

	CreatorId int64 `gorm:"<-:create"`
	UpdaterId int64
	Extra     datatypes.JSONType[ExternalPromotionExtra]

	AutoTimeStamp

	Promotion Promotion
}

func (d *ExternalPromotion) TableName() string {
	return TableNamePromotionRefer
}

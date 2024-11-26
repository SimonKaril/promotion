package model

type UserInvolvementStat struct {
	Id int64 `gorm:"primary_key"`

	UserId      int64 `gorm:"<-:create"`
	PromotionId int64 `gorm:"<-:create"`

	AutoTimeStamp

	Promotion Promotion
}

func (UserInvolvementStat) TableName() string {
	return TableNameUserInvolvementStat
}

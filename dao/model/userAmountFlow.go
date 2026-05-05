package model

import (
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

type UserAmountFlowExtra struct{}
type UserAmountFlow struct {
	Id                 int64           `gorm:"primary_key"`
	UserId             int64           `gorm:"<-:create"`
	PromotionId        int64           `gorm:"<-:create"`
	Currency           string          `gorm:"<-:create"`
	WithdrawAmountFlow decimal.Decimal //参加活动的时候提款要求流水的负数
	CurrentAmountFlow  decimal.Decimal //当前的流水值
	//PromotionAmountFlow decimal.Decimal `gorm:"<-:create"` //活动产生的流水,初始值是钱包的exactlyAmountFlow的负数，在每次结算时候更新
	Extra datatypes.JSONType[UserAmountFlowExtra]
	AutoTimeStamp
}

func (UserAmountFlow) TableName() string {
	return TableNameUserAmountFlow
}

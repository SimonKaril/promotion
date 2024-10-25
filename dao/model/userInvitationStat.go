package model

import "gorm.io/datatypes"

const TableNameUserInvitationStat = "user_invitation_stat"

type UserInvitationStatExtra struct{}

// UserInvitationStat 记录被邀请人， 邀请人，以及累计充值
type UserInvitationStat struct {
	Id                  int64 `gorm:"primary_key;AUTO_INCREMENT"`
	InviteeId           int64
	InviterId           int64
	CompanyId           int64
	InviteeRegisterTime int64
	InviterUserType     int32 // 会员类型 1直属会员 2代理会员
	Disbursed           bool
	InviteeDisbursed    bool
	Extra               datatypes.JSONType[UserInvitationStatExtra]
	AgentId             int64
	AutoTimeStamp
}

func (UserInvitationStat) TableName() string {
	return TableNameUserInvitationStat
}

type UserInvitationStatExt struct {
	InviterId               int64 `json:"inviterId"`
	LastInviteeRegisterTime int64 `json:"last_register_time"`
}

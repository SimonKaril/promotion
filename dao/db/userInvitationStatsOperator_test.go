package db

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"testing"
	"time"
)

func setupUserInvitationStatsTestDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:tRyf6U58C1EI@tcp(192.168.86.179:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Info)})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	return db
}
func TestUserInvitationStatsOperator_CountGroupByInviter(t *testing.T) {
	db := setupUserInvitationStatsTestDatabase(t)
	operator := newUserInvitationStatsOpr(*db)

	ctx := context.Background()
	inviteeId := int64(10013)
	inviterId := int64(10011)
	companyId := int64(10000)
	userType := promEnum.DirectMember
	initStat := &model.UserInvitationStat{
		InviteeId:           inviteeId,
		InviterId:           inviterId,
		CompanyId:           companyId,
		InviteeRegisterTime: time.Now().UnixMilli() - 10,
		InviterUserType:     int32(userType),
	}
	created, err := operator.Create(ctx, initStat)
	if err != nil {
		t.Fatalf("failed to create: %v", err)
		return
	}

	inviter, err := operator.CountGroupByInviter(ctx)
	if err != nil {
		t.Fatalf("failed to CountGroupByInviter: %v", err)
		return
	}
	if inviter[inviterId] < 1 {
		t.Fatalf("failed to CountGroupByInviter: %v", inviter)
	}

	db.Unscoped().Delete(created)
}

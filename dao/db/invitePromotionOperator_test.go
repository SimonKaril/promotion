package db

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"testing"
)

func setupInvitePromotionDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:tRyf6U58C1EI@tcp(192.168.86.179:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	return db
}
func TestInvitePromotionOperator_Create(t *testing.T) {
	db := setupInvitePromotionDatabase(t)
	operator := newInvitePromotionOpr(*db)

	ctx := context.Background()
	toCreate := &model.InvitePromotion{}
	created, err := operator.Create(ctx, toCreate)
	if err != nil {
		t.Fatalf("failed to create: %v", err)
	}
	fmt.Println(created)
}

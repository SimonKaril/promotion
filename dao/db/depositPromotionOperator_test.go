package db

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"testing"
)

func setupDepositPromotionTestDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:tRyf6U58C1EI@tcp(192.168.86.179:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Info)})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	return db
}
func TestDepositPromotionOperator_List(t *testing.T) {
	db := setupDepositPromotionTestDatabase(t)
	operator := newDepositPromotionOpr(*db)
	ps, count, err := operator.List(context.Background(), PromotionFilterScope(EventTimeScope(1719828843000), PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeDeposit))))
	if err != nil {
		t.Fatalf("failed to count promotion events: %v", err)
	}
	fmt.Printf("promotion events count: %d\n", count)
	fmt.Printf("promotion events ps: %v\n", ps)
	for _, p := range ps {
		assert.Equal(t, int(promotion.PromotionType_PromotionTypeDeposit), int(p.Promotion.Key))
	}
}

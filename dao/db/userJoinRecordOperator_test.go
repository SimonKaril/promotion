package db

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"testing"
)

func setupUserJoinRecordTestDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:123456@tcp(localhost:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Info)})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	return db
}

func TestUserJoinRecordOperator_Update(t *testing.T) {
	db := setupUserJoinRecordTestDatabase(t)
	operator := newUserJoinRecordOperator(*db)
	m := []*model.UserJoinRecord{
		{
			Id:           15,
			UserId:       1000,
			CompleteTime: 1000000000000,
		},
	}
	// gorm的save方法需要提供全字段除了标记了`gorm:"<-:create"`和主键字段，否则会更新为零值
	// 如果是model slice或者array，会执行INSERT INTO ... ON DUPLICATE KEY UPDATE
	// 如果是model携带id字段，会执行UPDATE ... WHERE id = ?，如果id不存在不会报错，而是执行INSERT INTO id会直接使用传入的id不会遵守自增
	// 如果是model不携带id字段，会执行INSERT INTO ...
	err := operator.Save(context.Background(), m...)
	if err != nil {
		t.Fatalf("failed to update user involvement stat: %v", err)
	}
}

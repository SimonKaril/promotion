package db

import (
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"testing"
	"time"
)

type RewardEventTest struct {
	Id         int64
	EventName  string
	EventStart int64
	EventEnd   int64
}

func setupDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:tRyf6U58C1EI@tcp(192.168.86.179:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	if err := db.AutoMigrate(&RewardEventTest{}); err != nil {
		t.Fatalf("failed to migrate database: %v", err)
	}
	now := time.Now().UnixMilli()
	events := []RewardEventTest{
		{EventName: "Event 1", EventStart: now, EventEnd: now + time.Hour.Milliseconds()},                                // 1 hour event from now
		{EventName: "Event 2", EventStart: now + time.Hour.Milliseconds(), EventEnd: now + time.Hour.Milliseconds()*2},   // Overlapping next hour
		{EventName: "Event 3", EventStart: now + time.Hour.Milliseconds()*2, EventEnd: now + time.Hour.Milliseconds()*3}, // Non-overlapping next
	}
	if err := db.Create(&events).Error; err != nil {
		t.Fatalf("Failed to seed database: %v", err)
	}

	return db
}

func TestPromotionEventOverlapScope(t *testing.T) {
	db := setupDatabase(t)
	defer db.Exec("DROP TABLE `reward_event_tests`")

	tests := []struct {
		name     string
		start    int64
		end      int64
		expected int64
	}{
		{
			name:     "Overlap start of first event",
			start:    time.Now().UnixMilli() - 30*time.Minute.Milliseconds(), // 30 minutes before now
			end:      time.Now().UnixMilli() + 30*time.Minute.Milliseconds(), // 30 minutes after now in ms
			expected: 1,
		},
		{
			name:     "During second event only",
			start:    time.Now().UnixMilli() + time.Hour.Milliseconds() + 10*time.Minute.Milliseconds(),
			end:      time.Now().UnixMilli() + 2*time.Hour.Milliseconds() - 10*time.Minute.Milliseconds(), // Middle of the second event
			expected: 1,
		},
		{
			name:     "Overlap end of third only",
			start:    time.Now().UnixMilli() + 3*time.Hour.Milliseconds() - 10*time.Minute.Milliseconds(),
			end:      time.Now().UnixMilli() + 3*time.Hour.Milliseconds() + 10*time.Minute.Milliseconds(), // Middle of the second event
			expected: 1,
		},
		{
			name:     "Cover all events",
			start:    time.Now().UnixMilli() - 10*time.Minute.Milliseconds(),
			end:      time.Now().UnixMilli() + time.Hour.Milliseconds()*4, // Middle of the second event
			expected: 3,
		},
		{
			name:     "No overlap on the left",
			start:    time.Now().UnixMilli() - time.Minute.Milliseconds()*30, // Well after all events
			end:      time.Now().UnixMilli() - time.Minute.Milliseconds()*5,
			expected: 0,
		},
		{
			name:     "No overlap on the right",
			start:    time.Now().UnixMilli() + time.Hour.Milliseconds()*5, // Well after all events
			end:      time.Now().UnixMilli() + time.Hour.Milliseconds()*6,
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var count int64
			db.Model(&RewardEventTest{}).Scopes(PromotionEventOverlapScope(tt.start, tt.end)).Count(&count)
			assert.Equal(t, tt.expected, count, "unexpected number of overlapping events")

		})
	}
}

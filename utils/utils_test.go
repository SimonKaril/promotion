package utils

import (
	"testing"
)

func TestGetTodayStartEndFromTimestamp(t *testing.T) {
	start, end := GetTodayStartEndFromTimestamp(0, "Asia/Shanghai")
	t.Log(start, end)
}

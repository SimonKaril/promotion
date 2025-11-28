package utils

import (
	"context"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"testing"
	"time"
)

func TestGetTodayStartEndFromTimestamp(t *testing.T) {
	start, end := GetTodayStartEndFromTimestamp(0, "Asia/Shanghai")
	t.Log(start, end)

	p := &promotion.Promotion{CompanyId: 10002, CurrencyCode: []string{"USDT", "CNY"}}
	logx.WithContext(context.Background()).Errorf("%+v", p)
}

func TestTimeLocationName(t *testing.T) {
	arr2 := make([]int64, 0)
	if arr2 == nil {
		t.Log("arr2 is nil")
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Log("loadLocation err:", err)
	}
	t.Log(loc.String())
}

func TestTimestampToDate(t1 *testing.T) {
	var (
		ts       int64
		timezone string
		isStart  bool
	)
	ts = 1761149032000
	timezone = "Asia/Shanghai"
	isStart = true

	tz := time.UTC
	if lc, err := time.LoadLocation(timezone); err == nil {
		tz = lc
	}
	t := time.UnixMilli(ts)
	var day time.Time
	if isStart {
		day = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, tz)
	} else {
		day = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 1e9-1, tz)
	}
	date := day.Format("2006-01-02")
	t1.Log(date)
}

func TestCalculateTimeDayDifference(t *testing.T) {
	lastSignDaySub := CalculateTimeDayDifference(1761236641790, time.Now().UnixMilli(), "Asia/Shanghai")
	t.Log(lastSignDaySub)

	lastSignDaySub = CalculateTimeDayDifference(1764116633650+(2-1)*24*3600*1000, 1764288339000, "Asia/Shanghai")
	t.Log(lastSignDaySub)
}

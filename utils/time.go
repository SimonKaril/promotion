package utils

import "time"

func CalculateTimeDayDifference(timestamp1, timestamp2 int64, timezone string) int {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	time1 := time.UnixMilli(timestamp1).In(loc)
	time2 := time.UnixMilli(timestamp2).In(loc)

	time1 = time.Date(time1.Year(), time1.Month(), time1.Day(), 0, 0, 0, 0, loc)
	time2 = time.Date(time2.Year(), time2.Month(), time2.Day(), 0, 0, 0, 0, loc)

	return int(time2.Sub(time1).Hours() / 24)
}

func GetTodayStartEndFromTimestamp(timestamp int64, timezone string) (start, end int64) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	time1 := time.UnixMilli(timestamp).In(loc)
	startTime := time.Date(time1.Year(), time1.Month(), time1.Day(), 0, 0, 0, 0, loc)
	start = startTime.UnixMilli()
	end = startTime.AddDate(0, 1, 1).Add(-1 * time.Second).UnixMilli()
	return
}

func TimeConvertByTimezone(timestamp int64, timezone string) int64 {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	t := time.UnixMilli(timestamp).In(loc)
	_, offsetSec := t.Zone()
	return timestamp + int64(offsetSec)*1000
}

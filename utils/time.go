package utils

import "time"

func CalculateTimeDayDifference(timestamp1, timestamp2 int64, timezone string) int {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	time1 := time.UnixMilli(timestamp1)
	time2 := time.UnixMilli(timestamp2)

	time1 = time.Date(time1.Year(), time1.Month(), time1.Day(), 0, 0, 0, 0, loc)
	time2 = time.Date(time2.Year(), time2.Month(), time2.Day(), 0, 0, 0, 0, loc)

	return int(time2.Sub(time1).Hours() / 24)
}

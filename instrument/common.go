package instrument

import "time"

func GetStartAndEndOfTodayByTimezone(timezone string) (int64, int64) {
	//now := time.Now().UTC()
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
	return start, end
}

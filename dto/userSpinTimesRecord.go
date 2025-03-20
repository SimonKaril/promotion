package dto

import (
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
)

func UserSpinTimesRecordDto(m *model.UserSpinTimesRecord) *promotion.UserLotteryTimesRecord {
	if m == nil {
		return nil
	}
	return &promotion.UserLotteryTimesRecord{
		Timestamp:           m.CreateTime,
		LastDayResidueTimes: int64(m.LastDayResidueTimes),
		SystemGiftTimes:     int64(m.SystemGiftTimes),
		ManualGiftTimes:     int64(m.ManualGiftTimes),
		UsedTimes:           int64(m.UsedTimes),
		ResidueTimes:        int64(m.ResidueTimes),
	}
}

func UserSpinTimesRecordsDto(ms []*model.UserSpinTimesRecord) []*promotion.UserLotteryTimesRecord {
	res := make([]*promotion.UserLotteryTimesRecord, len(ms))
	for i, m := range ms {
		res[i] = UserSpinTimesRecordDto(m)
	}
	return res
}

package dto

import (
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
)

func UserSpinTimesDetailRecordDto(m *model.UserSpinTimesDetailRecord) *promotion.UserLotteryTimesRecordDetail {
	if m == nil {
		return nil
	}
	resp := &promotion.UserLotteryTimesRecordDetail{
		Timestamp: m.CreateTime,
		Operation: promotion.LuckyWheelLotteryTimesOperation(m.OperationType),
	}
	switch m.OperationType {
	case 1:
		resp.GiftTimes = int64(m.Times)
	case 2:
		resp.GiftTimes = int64(m.Times)
	case 3:
		resp.UsedTimes = int64(m.Times)
	}
	return resp
}

func UserSpinTimesDetailRecordsDto(ms []*model.UserSpinTimesDetailRecord) []*promotion.UserLotteryTimesRecordDetail {
	res := make([]*promotion.UserLotteryTimesRecordDetail, len(ms))
	for i, m := range ms {
		res[i] = UserSpinTimesDetailRecordDto(m)
	}
	return res
}

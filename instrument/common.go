package instrument

import (
	"fmt"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"time"
)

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

func IsPrizeAllLimited(prizes []*model.LuckyWheelPrize) bool {
	for _, prize := range prizes {
		if prize.Bonus+prize.AmountAwarded < prize.AmountLimit {
			return false
		}
	}

	return true
}

func Spin(prizes []*model.LuckyWheelPrize, limited bool) *model.LuckyWheelPrize {
	if len(prizes) == 0 {
		return nil
	}

	random := int32(utils.GetRandomNumber(0, promEnum.SumLuckyWheelPrizeProbability))
	var cumulative int32
	var awarded model.LuckyWheelPrize
	var index int

	for i, prize := range prizes {
		if limited {
			if prize.Bonus == 0 {
				awarded = *prize
				break
			}
			continue
		}

		cumulative += prize.Probability
		if random < cumulative {
			awarded = *prize
			index = i
			break
		}
	}

	if !limited && awarded.Bonus+awarded.AmountAwarded > awarded.AmountLimit {
		prizes = append(prizes[:index], prizes[index+1:]...)
	} else {
		return &awarded
	}

	return Spin(prizes, limited)
}

func GetLuckWheelTransactionId(userId, promotionId, prizeId int64) string {
	microSec := time.Now().UnixNano() / 1e3
	// 生成唯一的transactionId
	// 格式 currentTime[userId-promotionId-prizeId]
	return fmt.Sprintf("%d[%d-%d-%d]", microSec, userId, promotionId, prizeId)
}

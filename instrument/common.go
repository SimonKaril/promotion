package instrument

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/base"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"runtime/debug"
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

func IsPrizeOrTimesAllLimited(prizes []*model.LuckyWheelPrize) bool {
	for _, prize := range prizes {
		if prize.Extra.Data().TimesLimit > 0 && prize.Extra.Data().TimesAwarded < prize.Extra.Data().TimesLimit {
			return false
		}
		if prize.AmountLimit > 0 && prize.Bonus+prize.AmountAwarded < prize.AmountLimit {
			return false
		}
	}

	return true
}

func Spin(prizes *[]*model.LuckyWheelPrize) *model.LuckyWheelPrize {
	if len(*prizes) == 0 {
		return nil
	}

	var maxProbability int32
	for _, prize := range *prizes {
		maxProbability += prize.Probability
	}
	if maxProbability <= 0 { //如果只剩下0的奖项返回所有奖项已抽完
		return nil
	}

	random := int32(utils.GetRandomNumber(0, int(maxProbability)))
	var cumulative int32
	var awarded *model.LuckyWheelPrize
	var index int

	for i, prize := range *prizes {
		cumulative += prize.Probability
		if random < cumulative {
			awarded = prize
			index = i
			break
		}
	}

	if awarded != nil &&
		((awarded.AmountLimit > 0 && awarded.Bonus+awarded.AmountAwarded > awarded.AmountLimit) ||
			(awarded.Extra.Data().TimesLimit > 0 && awarded.Extra.Data().TimesAwarded >= awarded.Extra.Data().TimesLimit)) {
		*prizes = append((*prizes)[:index], (*prizes)[index+1:]...)
	} else {
		return awarded
	}

	return Spin(prizes)
}

func GetLuckyWheelPromotionTransactionId(userId, promotionId, prizeId int64) string {
	microSec := time.Now().UnixNano() / 1e3
	// 生成唯一的transactionId
	// 格式 currentTime[userId-promotionId-prizeId]
	return fmt.Sprintf("%d[%d-%d-%d]", microSec, userId, promotionId, prizeId)
}

func GetStartAndEndOfDaysByTimezone(timezone string, day int32, prom *model.Promotion) (start, end int64) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)

	switch day {
	case 1:
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
		end = time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
		//yesterday := now.AddDate(0, 0, -1)
		//start = time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, loc).UnixMilli()
		//end = time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
		return
	case 7:
		eventStartTime := time.UnixMilli(prom.EventStart).In(loc)
		offset := int(time.Monday - now.Weekday())
		if offset > 0 {
			offset -= 7
		}
		weekStart := time.Date(now.Year(), now.Month(), now.Day()+offset, 0, 0, 0, 0, loc)
		// 计算当前周的结束时间（星期日）
		weekEnd := weekStart.AddDate(0, 0, 6).Add(time.Hour*23 + time.Minute*59 + time.Second*59)
		if eventStartTime.After(weekStart) {
			weekStart = eventStartTime
		}
		return weekStart.UnixMilli(), weekEnd.UnixMilli()
	case 30:
		eventStartTime := time.UnixMilli(prom.EventStart).In(loc)
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		// 计算下个月的开始时间，然后减去一秒，得到当前月的结束时间
		monthEnd := monthStart.AddDate(0, 1, 0).Add(-time.Second)
		if eventStartTime.After(monthStart) {
			monthStart = eventStartTime
		}
		return monthStart.UnixMilli(), monthEnd.UnixMilli()
	default:
		return
	}
}

func FetchModelDiff(original, updated interface{}) ([]byte, []byte, error) {
	o, u, err := utils.CalculateMapDifferences(original, updated, utils.DifferenceConfig{
		FieldNamesMapping:  base.NaturalKey,
		FieldValuesMapping: base.NaturalValue,
	})
	if err != nil {
		return nil, nil, err
	}
	return o, u, nil
}

func RandString(l int) string {
	// 生成 16 个字节（=32 个 hex 字符）
	b := make([]byte, l/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func SafeRun(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			logx.Errorf("SafeRun [PANIC] %v\n", r)
			debug.PrintStack()
		}
	}()
	fn()
}

func TransformMemberTypeToSingle(memberTypes []int32) int64 {
	if len(memberTypes) == 0 {
		return -1
	}
	var memberType int64
	for _, v := range memberTypes {
		memberType += 1 << v
	}

	return memberType
}

func WithMemberTypes(types ...int32) db.Scopef {
	return func(db *gorm.DB) *gorm.DB {
		var mask int32
		for _, t := range types {
			mask += 1 << t // 注意：如果你定义类型从1开始，就用 1<<t；如果从0开始，则用 1<<(t-1)
		}
		return db.Where("member_type & ? = ?", mask, mask)
	}
}

func DecodeUserTypes(mask int64) []int32 {
	var types []int32
	for i := 1; i <= 5; i++ { // 目前最多支持2种类型，放宽到5种
		if mask&(1<<i) > 0 {
			types = append(types, int32(i))
		}
	}
	return types
}

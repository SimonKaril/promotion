package utils

import (
	"context"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"testing"
)

func TestGetTodayStartEndFromTimestamp(t *testing.T) {
	start, end := GetTodayStartEndFromTimestamp(0, "Asia/Shanghai")
	t.Log(start, end)

	p := &promotion.Promotion{CompanyId: 10002, CurrencyCode: []string{"USDT", "CNY"}}
	logx.WithContext(context.Background()).Errorf("%+v", p)
}

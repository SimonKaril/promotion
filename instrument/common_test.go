package instrument

import (
	"context"
	"flag"
	"fmt"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/r3labs/diff/v3"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/conf"
	"gorm.io/datatypes"
	"testing"
)

var configFile = flag.String("f", "../etc/local.yaml", "the config file")

func TestGetStartAndEndOfDaysByTimezone(t *testing.T) {
	start, end :=
		GetStartAndEndOfTodayByTimezone("Asia/Shanghai")
	t.Log(start, end)
}

func TestFetchModelDiff(t *testing.T) {
	ori := model.LuckyWheelPromotion{
		Promotion: model.Promotion{
			Extra: datatypes.NewJSONType(model.PromotionExtra{
				Contents: map[string]model.LocalizedContent{},
			}),
		},
		LuckyWheelConditionList: []model.LuckyWheelCondition{
			{
				Id: 2,
				CurrencyAmountInfo: []model.LuckyWheelConditionCurrency{
					{
						Currency:               "USDT",
						AmountRequire:          decimal.NewFromInt(100),
						TotalAmountRequire:     decimal.NewFromInt(101),
						TotalFlowAmountRequire: decimal.NewFromInt(102),
					},
				},
			},
		},
	}
	udt := model.LuckyWheelPromotion{
		Promotion: model.Promotion{
			Extra: datatypes.NewJSONType(model.PromotionExtra{
				Contents: map[string]model.LocalizedContent{
					"zh-cn": {
						Title: "已经改了",
					},
				},
			}),
		},
		LuckyWheelConditionList: []model.LuckyWheelCondition{
			{
				Id: 3,
				CurrencyAmountInfo: []model.LuckyWheelConditionCurrency{
					{
						Currency:               "CNY",
						AmountRequire:          decimal.NewFromInt(200),
						TotalAmountRequire:     decimal.NewFromInt(201),
						TotalFlowAmountRequire: decimal.NewFromInt(202),
					},
				},
			},
		},
	}

	oriMap := StructToMapReflect(ori)
	updMap := StructToMapReflect(udt)

	changelog, _ := diff.Diff(oriMap, updMap)
	for _, change := range changelog {
		fmt.Printf("%+v\n", change)
	}
}

func TestRecordOperationLog(t *testing.T) {

	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
		TraceID: RandString(32),
		SpanID:  RandString(16),
	})

	//RecordOperationLog(ctx, svcCtx, RecordLogContext{
	//	Origin:        map[string]interface{}{"ResidueTimes": "USDT:2", "PrizeId": 0},
	//	Updated:       map[string]interface{}{"ResidueTimes": "USDT:1", "PrizeId": 1},
	//	Action:        opsLog.ActionType_UPDATE,
	//	FirstModule:   opsLog.FirstModule_USER,
	//	SecondModule:  "会员",
	//	ActionContent: "手动修改抽奖次数",
	//	RpcApi:        "promotion.ChangeUserLotteryTimes",
	//	TargetUserId:  1,
	//})

	ori := model.LuckyWheelPromotion{
		Promotion: model.Promotion{},
		LuckyWheelConditionList: []model.LuckyWheelCondition{
			{
				CurrencyAmountInfo: []model.LuckyWheelConditionCurrency{
					{
						Currency:               "USDT",
						AmountRequire:          decimal.NewFromInt(100),
						TotalAmountRequire:     decimal.NewFromInt(101),
						TotalFlowAmountRequire: decimal.NewFromInt(102),
					},
				},
			},
		},
	}
	udt := model.LuckyWheelPromotion{
		Promotion: model.Promotion{
			Title: "2222",
		},
		LuckyWheelConditionList: []model.LuckyWheelCondition{
			{
				CurrencyAmountInfo: []model.LuckyWheelConditionCurrency{
					{
						Currency:               "CNY",
						AmountRequire:          decimal.NewFromInt(200),
						TotalAmountRequire:     decimal.NewFromInt(201),
						TotalFlowAmountRequire: decimal.NewFromInt(202),
					},
				},
			},
		},
	}

	RecordOperationLog(ctx, svcCtx, RecordLogContext{
		Origin:        ori,
		Updated:       udt,
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_USER,
		SecondModule:  "会员",
		ActionContent: "手动修改抽奖次数",
		RpcApi:        "promotion.ChangeUserLotteryTimes",
		TargetUserId:  1,
		OperatorID:    11,
	})
}

func TestSignInPromotionLog(t *testing.T) {

	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
		TraceID: RandString(32),
		SpanID:  RandString(16),
	})

	ori := model.SignInPromotion{}
	udt := model.SignInPromotion{
		Promotion: model.Promotion{
			Title: "1111",
		},
		SignInPromotionConditionList: []model.SignInPromotionCondition{
			{
				Id: 2,
				CurrencyAmountInfoList: []model.SignInConditionCurrency{
					{
						Currency:               "USDT",
						AmountRequire:          decimal.NewFromInt(100),
						TotalAmountRequire:     decimal.NewFromInt(101),
						TotalFlowAmountRequire: decimal.NewFromInt(102),
						Extra: datatypes.NewJSONType(model.SignInConditionCurrencyExtra{
							PromotionRequireAmountFlowMultiplier: "1",
						}),
					},
				},
			},
		},
	}

	RecordOperationLog(ctx, svcCtx, RecordLogContext{
		Origin:        ori,
		Updated:       udt,
		Action:        opsLog.ActionType_ADD,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "会员",
		ActionContent: "手动修改抽奖次数",
		RpcApi:        "promotion.ChangeUserLotteryTimes",
		TargetUserId:  1,
	})

	oriMap := StructToMapReflect(ori)
	updMap := StructToMapReflect(udt)
	t.Log("ori map:", oriMap)
	t.Log("udt map:", updMap)
	changelog, _ := diff.Diff(oriMap, updMap)
	for _, change := range changelog {
		fmt.Printf("%+v\n", change)
	}
}

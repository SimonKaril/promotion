package db

import (
	"context"
	"fmt"
	"testing"

	"git.168tzi.com/cash/promotion/dao/model"

	"github.com/shopspring/decimal"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func setupInvitePromotionDatabase(t *testing.T) *gorm.DB {
	db, err := gorm.Open(mysql.Open("root:123456@tcp(localhost:3306)/cash_sys?charset=utf8mb4&parseTime=true"),
		&gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect database: %v", err)
	}

	return db
}
func TestInvitePromotionOperator_Create(t *testing.T) {
	db := setupInvitePromotionDatabase(t)
	operator := newInvitePromotionOpr(*db)

	ctx := context.Background()
	toCreate := &model.InvitePromotion{}
	created, err := operator.Create(ctx, toCreate)
	if err != nil {
		t.Fatalf("failed to create: %v", err)
	}
	fmt.Println(created)
}

type inviteBulkUpdateCase struct {
	name     string
	args     *BulkUpdateInviteArgs
	expected *model.InvitePromotion
}

func TestInvitePromotionOperator_BulkUpdates(t *testing.T) {
	db := setupInvitePromotionDatabase(t)
	ctx := context.Background()

	o := newInvitePromotionOpr(*db)

	tests := setupInviteBulkUpdateTestSuite()

	for i := 3; i < len(tests); i++ {
		t.Run(tests[i].name, func(t *testing.T) {
			err := o.BulkUpdates(ctx, tests[i].args)
			if err != nil {
				t.Errorf("BulkUpdates(%v, %v) = %v, want nil", ctx, tests[i].args, err)
			}
			fmt.Printf("updated promotion:\n%+v\n", tests[i].args.Promotion)
		})
	}

}

func setupInviteBulkUpdateTestSuite() []inviteBulkUpdateCase {

	testSuite := []inviteBulkUpdateCase{
		{
			name: "update promotion currency cny-vnd",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							Id:                                   2,
							PromotionReferId:                     4,
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(20),
									BetAmountThreshold:         decimal.NewFromInt(20),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "update existing condition multiplier and vnd requirement",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(50),
									BetAmountThreshold:         decimal.NewFromInt(50),
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							Id:                                   2,
							PromotionReferId:                     4,
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(100),
									BetAmountThreshold:         decimal.NewFromInt(100),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "add a new condition third condition",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(50),
									BetAmountThreshold:         decimal.NewFromInt(50),
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							Id:                                   2,
							PromotionReferId:                     4,
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(100),
									BetAmountThreshold:         decimal.NewFromInt(100),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
						{
							MinInvitees:                          10,
							MaxInvitees:                          15,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Currency:               "USDT",
									DepositAmountThreshold: decimal.NewFromInt(20),
									BetAmountThreshold:     decimal.NewFromInt(20),
									RewardAmountPerInvitee: decimal.NewFromInt(150),
								},
								{
									Currency:               "VND",
									DepositAmountThreshold: decimal.NewFromInt(200),
									BetAmountThreshold:     decimal.NewFromInt(200),
									RewardAmountPerInvitee: decimal.NewFromInt(250),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "delete a condition",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(50),
									BetAmountThreshold:         decimal.NewFromInt(50),
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							Id:                                   2,
							PromotionReferId:                     4,
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(100),
									BetAmountThreshold:         decimal.NewFromInt(100),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
					},
				},
				DeleteConditions: []model.InvitePromotionCondition{
					{
						Id: 3,
					},
				},
				DeleteConditionCurrencies: []model.InviteConditionCurrency{
					{
						Id: 5,
					},
					{
						Id: 6,
					},
				},
			},
		},
		{
			name: "add a new condition third condition",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(50),
									BetAmountThreshold:         decimal.NewFromInt(50),
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							Id:                                   2,
							PromotionReferId:                     4,
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(100),
									BetAmountThreshold:         decimal.NewFromInt(100),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
						{
							MinInvitees:                          10,
							MaxInvitees:                          15,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Currency:               "USDT",
									DepositAmountThreshold: decimal.NewFromInt(20),
									BetAmountThreshold:     decimal.NewFromInt(20),
									RewardAmountPerInvitee: decimal.NewFromInt(150),
								},
								{
									Currency:               "VND",
									DepositAmountThreshold: decimal.NewFromInt(200),
									BetAmountThreshold:     decimal.NewFromInt(200),
									RewardAmountPerInvitee: decimal.NewFromInt(250),
								},
							},
						},
					},
				},
			},
		},
		{
			name: "update add delete condition",
			args: &BulkUpdateInviteArgs{
				Promotion: &model.InvitePromotion{
					Id:          4,
					PromotionId: 4,
					UpdaterId:   10003,
					Promotion: model.Promotion{
						Id:           4,
						CompanyId:    10002,
						CurrencyCode: []string{"USDT", "VND"},
						TypeList:     []int32{1, 2, 3},
						Sort:         20,
						GameTypeList: nil,
					},
					InvitePromotionCustom: model.InvitePromotionCustom{
						Id:                   1,
						PromotionReferId:     4,
						ApplicableUserTypes:  []int32{1, 2},
						IsInviteePromotionOn: true,
						InviteePromotionCondition: model.InviteePromotionCondition{
							DateRangeLimit:                       5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InvitePromotionCustomCurrency{
								{
									Id:                      1,
									InvitePromotionCustomId: 1,
									Currency:                "USDT",
									DepositAmountThreshold:  decimal.Zero,
									BetAmountThreshold:      decimal.Zero,
									RewardAmount:            decimal.NewFromInt(1),
								},
								{
									Id:                      2,
									InvitePromotionCustomId: 1,
									Currency:                "VND",
									DepositAmountThreshold:  decimal.NewFromInt(1),
									BetAmountThreshold:      decimal.NewFromInt(1),
									RewardAmount:            decimal.NewFromInt(5),
								},
							},
						},
					},
					InvitationPromotionConditionList: []model.InvitePromotionCondition{
						{
							Id:                                   1,
							PromotionReferId:                     4,
							MinInvitees:                          1,
							MaxInvitees:                          5,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(2),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         1,
									InvitePromotionConditionId: 1,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.Zero,
									BetAmountThreshold:         decimal.Zero,
									RewardAmountPerInvitee:     decimal.NewFromInt(10),
								},
								{
									Id:                         2,
									InvitePromotionConditionId: 1,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(50),
									BetAmountThreshold:         decimal.NewFromInt(49), // update
									RewardAmountPerInvitee:     decimal.NewFromInt(100),
								},
							},
						},
						{
							PromotionReferId:                     4, // add condition
							MinInvitees:                          6,
							MaxInvitees:                          10,
							PromotionRequireAmountFlowMultiplier: decimal.NewFromInt(1),
							CurrencyAmountInfoList: []model.InviteConditionCurrency{
								{
									Id:                         3,
									InvitePromotionConditionId: 2,
									Currency:                   "USDT",
									DepositAmountThreshold:     decimal.NewFromInt(10),
									BetAmountThreshold:         decimal.NewFromInt(10),
									RewardAmountPerInvitee:     decimal.NewFromInt(50),
								},
								{
									Id:                         4,
									InvitePromotionConditionId: 2,
									Currency:                   "VND",
									DepositAmountThreshold:     decimal.NewFromInt(100),
									BetAmountThreshold:         decimal.NewFromInt(100),
									RewardAmountPerInvitee:     decimal.NewFromInt(150),
								},
							},
						},
					},
				},
				DeleteConditions: []model.InvitePromotionCondition{
					{
						Id: 4,
					},
				},
				DeleteConditionCurrencies: []model.InviteConditionCurrency{
					{
						Id: 7,
					},
					{
						Id: 8,
					},
				},
			},
		},
	}

	return testSuite
}

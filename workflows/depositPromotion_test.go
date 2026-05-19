package workflows

import (
	"context"
	"testing"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
)

func TestLookupFirstDepositPromotionCondition(t *testing.T) {
	order := &mqMsg.DepositOrder{
		Id:                    5533142,
		CompanyId:             10002,
		UserId:                13991,
		CreatorId:             13991,
		Currency:              "USDT",
		DepositConfigId:       213,
		PayModeId:             104,
		MerchantId:            57,
		PayTypeId:             "vnd",
		Amount:                decimal.NewFromFloat(38.14925),
		Fee:                   decimal.Zero,
		RealFee:               decimal.NewFromFloat(3.814925),
		MerchantUniqueOrderId: "010009OIYPWW2ZGRCF7IHWVYCB7JLYNYIQ",
		ThirdPartyStatus:      1,
		ProcessStatus:         4,
		TransactionStatus:     0,
		RequireAmountFlow:     decimal.NewFromFloat(34.334325),
		DepositType:           0,
		DepositSubType:        0,
		AdminId:               0,
		DepositStatus:         1,
		CreateTime:            1748059985498,
		UpdateTime:            1748060043578,
		DeleteTime:            0,
		DepositConfig: mqMsg.DepositConfig{
			Id:         213,
			UserId:     10002,
			Currency:   "VND",
			CreateTime: 1733378921971,
			UpdateTime: 1747279118118,
			DeleteTime: 0,
		},
		PayCurrency: "VND",
		PayAmount:   decimal.NewFromFloat(1000000),
	}

	prom := &model.FirstDepositPromotion{
		Id:                  1,
		PromotionId:         1,
		DepositConfigIdList: []int64{213},
		CreatorId:           1,
		UpdaterId:           1,
		Extra:               datatypes.JSONType[model.FirstDepositPromotionExtra]{},
		AutoTimeStamp:       model.AutoTimeStamp{},
		Promotion:           model.Promotion{},
		FirstDepositPromotionConditionList: []model.FirstDepositPromotionCondition{
			{
				Id: 270,
				CurrencyAmountInfoList: []model.FirstDepositConditionCurrency{
					{
						AmountRequire:   decimal.NewFromFloat(20),
						Currency:        "USDT",
						PromotionStable: decimal.NewFromInt(6),
					},
					{
						AmountRequire:   decimal.NewFromFloat(100000),
						Currency:        "VND",
						PromotionStable: decimal.NewFromInt(6000),
					},
				},
			},
		},
	}

	lookupFirstDepositPromotionCondition(context.Background(), order, prom)
}

func TestDepositPromotionCondition(t *testing.T) {
	condition, curCond := getCondition(t)
	t.Logf("condition: %+v\ncurCond: %+v", condition, curCond)
}

// --- 状态机 catch_dup 复用相关辅助函数测试 ---

func makeDepositCandidate(transactionId string, promotionId, conditionId int64) *model.PromotionTransaction {
	return &model.PromotionTransaction{
		TransactionId: transactionId,
		PromotionId:   promotionId,
		ConditionId:   conditionId,
		UserId:        100,
	}
}

// TestMatchAndRewriteForReuse_AllStatus1Match 模拟"上一次 attempt 已成功，但响应丢失，retry 撞唯一键"：
// 所有候选都能匹配到 status=1 行 → 把 req.PromotionList[i].TransactionId 改写为既有的 NewUniqueKey，
// 合成 success 响应返回
func TestMatchAndRewriteForReuse_AllStatus1Match(t *testing.T) {
	c1 := makeDepositCandidate("ORDER-1", 1, 10)
	c2 := makeDepositCandidate("ORDER-1", 2, 20)
	candidates := []*model.PromotionTransaction{c1, c2}

	c1.NewUniqueKey = "FRESH-K1"
	c2.NewUniqueKey = "FRESH-K2"

	req := &cashFlow.GrantPromotionRequest{
		PromotionList: []*cashFlow.PromotionInfo{
			{TransactionId: c1.NewUniqueKey},
			{TransactionId: c2.NewUniqueKey},
		},
	}

	granted := promEnum.PromotionTransactionStatusGranted
	existing := []*model.PromotionTransaction{
		{TransactionId: c1.TransactionId, PromotionId: c1.PromotionId, ConditionId: c1.ConditionId, NewUniqueKey: "NUK-1", Status: &granted},
		{TransactionId: c2.TransactionId, PromotionId: c2.PromotionId, ConditionId: c2.ConditionId, NewUniqueKey: "NUK-2", Status: &granted},
	}

	resp, ok := matchAndRewriteForReuse(candidates, req, existing)
	if !ok {
		t.Fatalf("expected ok=true, got false")
	}
	if resp == nil || resp.BaseResp == nil || resp.BaseResp.Code != svcErr.Success {
		t.Fatalf("expected success resp, got: %+v", resp)
	}
	if req.PromotionList[0].TransactionId != "NUK-1" || req.PromotionList[1].TransactionId != "NUK-2" {
		t.Fatalf("req.PromotionList not rewritten with existing NewUniqueKey: %+v", req.PromotionList)
	}
}

// TestMatchAndRewriteForReuse_PartialMatchReturnsFalse: 部分候选缺失 existing → ok=false（让上层回 error 等对账）
func TestMatchAndRewriteForReuse_PartialMatchReturnsFalse(t *testing.T) {
	c1 := makeDepositCandidate("ORDER-1", 1, 10)
	c2 := makeDepositCandidate("ORDER-1", 2, 20)
	candidates := []*model.PromotionTransaction{c1, c2}
	req := &cashFlow.GrantPromotionRequest{
		PromotionList: []*cashFlow.PromotionInfo{
			{TransactionId: "tmp-1"},
			{TransactionId: "tmp-2"},
		},
	}

	granted := promEnum.PromotionTransactionStatusGranted
	existing := []*model.PromotionTransaction{
		{TransactionId: c1.TransactionId, PromotionId: c1.PromotionId, ConditionId: c1.ConditionId, NewUniqueKey: "NUK-1", Status: &granted},
	}

	if _, ok := matchAndRewriteForReuse(candidates, req, existing); ok {
		t.Fatalf("expected ok=false on partial match, got true")
	}
}

// TestMatchAndRewriteForReuse_OnlyStatus0ReturnsFalse: 命中的存量行 status=0
// 意味着上次 attempt 死在了"insert 完成、status=1 update 之前"，gRPC 是否真跑过未知 → ok=false
func TestMatchAndRewriteForReuse_OnlyStatus0ReturnsFalse(t *testing.T) {
	c1 := makeDepositCandidate("ORDER-1", 1, 10)
	candidates := []*model.PromotionTransaction{c1}
	req := &cashFlow.GrantPromotionRequest{
		PromotionList: []*cashFlow.PromotionInfo{{TransactionId: "tmp-1"}},
	}

	pending := promEnum.PromotionTransactionStatusPending
	existing := []*model.PromotionTransaction{
		{TransactionId: c1.TransactionId, PromotionId: c1.PromotionId, ConditionId: c1.ConditionId, NewUniqueKey: "NUK-PENDING", Status: &pending},
	}

	if _, ok := matchAndRewriteForReuse(candidates, req, existing); ok {
		t.Fatalf("expected ok=false on status=0 existing, got true")
	}
	if req.PromotionList[0].TransactionId != "tmp-1" {
		t.Fatalf("req.PromotionList[0].TransactionId should not be rewritten when ok=false, got %s", req.PromotionList[0].TransactionId)
	}
}

// TestMatchAndRewriteForReuse_DuplicateExistingReturnsFalse 守住"DB 唯一索引意外缺失/被绕过"的边界：
// existing 中出现两条 (transaction_id, promotion_id, condition_id) 完全相同的行（且 delete_time=0）→ 拒绝匹配
func TestMatchAndRewriteForReuse_DuplicateExistingReturnsFalse(t *testing.T) {
	c1 := makeDepositCandidate("ORDER-1", 1, 10)
	candidates := []*model.PromotionTransaction{c1}
	req := &cashFlow.GrantPromotionRequest{
		PromotionList: []*cashFlow.PromotionInfo{{TransactionId: "tmp-1"}},
	}

	granted := promEnum.PromotionTransactionStatusGranted
	existing := []*model.PromotionTransaction{
		{TransactionId: c1.TransactionId, PromotionId: c1.PromotionId, ConditionId: c1.ConditionId, NewUniqueKey: "NUK-1", Status: &granted},
		{TransactionId: c1.TransactionId, PromotionId: c1.PromotionId, ConditionId: c1.ConditionId, NewUniqueKey: "NUK-2", Status: &granted},
	}

	if _, ok := matchAndRewriteForReuse(candidates, req, existing); ok {
		t.Fatalf("expected ok=false on duplicate existing rows, got true")
	}
}

func TestCollectJoinRecordIds(t *testing.T) {
	records := []*model.UserJoinRecord{
		{Id: 7},
		{Id: 0}, // 0 表示未持久化记录，应被过滤
		{Id: 9},
		nil, // nil 也应被过滤
	}
	ids := collectJoinRecordIds(records)
	if len(ids) != 2 || ids[0] != 7 || ids[1] != 9 {
		t.Fatalf("collectJoinRecordIds unexpected: %+v", ids)
	}
}

func getCondition(t *testing.T) (*model.DepositPromotionCondition, *model.DepositConditionCurrency) {
	conditions := []model.DepositPromotionCondition{
		{Id: 1,
			PromotionReferId:                 1,
			TotalAmountRequireDateRangeLimit: 1,
			PromotionDateRangeLimit:          0,
			PromotionTimesLimit:              0,
			CurrencyAmountInfoList: []model.DepositConditionCurrency{
				{
					AmountRequire: decimal.NewFromFloat(20),
					Currency:      "USDT",
				},
				{
					AmountRequire: decimal.NewFromFloat(20),
					Currency:      "CNY",
				},
			},
			Extra:         datatypes.JSONType[model.DepositPromotionConditionExtra]{},
			AutoTimeStamp: model.AutoTimeStamp{},
		},
	}
	for _, condition := range conditions {
		logx.WithContext(context.Background()).Infof("lookupDepositPromotionCondition order:%+v condition: %+v", condition)
		conditionCurrency := depositConditionCurrencyLocator(condition.CurrencyAmountInfoList).GetCurrencyInfo("USDT")
		if conditionCurrency == nil {
			t.Errorf("deposit promotion condition currency is nil")
		}
		t.Logf("deposit promotion condition currency is %v", conditionCurrency)
		return &condition, conditionCurrency
	}

	return nil, nil
}

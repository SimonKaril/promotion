package workflows

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"gorm.io/gorm"
)

const (
	InvitePromotionDisbursementWorkflowTaskQueue = "invite-promotion-disbursement-workflow"
)

type PromotionDisbursement struct {
	TransactionId string
	UserId        int64
}

func InvitePromotionDisbursementWorkflow(ctx workflow.Context, input PromotionDisbursement) (string, error) {
	retryPolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        600 * time.Second,
		MaximumAttempts:        10,
		NonRetryableErrorTypes: []string{},
	}

	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
	}
	ctx = workflow.WithActivityOptions(ctx, options)

	var tran *model.PromotionTransaction
	err := workflow.ExecuteActivity(ctx, GetPromotionTransactionActivity, input.TransactionId).Get(ctx, &tran)
	if err != nil {
		return "", err
	}

	if tran == nil {
		return "", errors.New(fmt.Sprintf("transaction %s not found", input.TransactionId))
	}

	invitePromotion := tran.Extra.Data().InvitePromotionSnapshot
	if invitePromotion == nil {
		return "", errors.Errorf("invite promotion of promotion transaction: %d is nil", tran.Id)
	}

	var (
		userId                      int64
		currency                    string
		amount                      decimal.Decimal
		requireAmountFlowMultiplier *decimal.Decimal
	)

	userId = tran.UserId
	amount = tran.Amount

	// receivedData中的userId为邀请人id
	// 如果promotion transaction的userId是邀请人id，则是邀请人奖励, 否则是被邀请人奖励\
	// 邀请人奖励流水倍数在InvitationPromotionCondition， 被邀请人奖励流水倍数在InviteePromotionCondition
	if userId == input.UserId {
		requireAmountFlowMultiplier, currency = findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion, tran.ConditionId, tran.ConditionCurrencyId)
	} else {
		promCustom := invitePromotion.InvitePromotionCustom
		requireAmountFlowMultiplier = &promCustom.PromotionRequireAmountFlowMultiplier
		for _, currencyInfo := range promCustom.CurrencyAmountInfoList {
			if currencyInfo.Id == tran.ConditionCurrencyId {
				currency = currencyInfo.Currency
				break
			}
		}
	}

	if requireAmountFlowMultiplier == nil || currency == "" {
		lookupErr := errors.Errorf("requireAmountFlowMultiplier currency is undefined promotion(%+v) transaction (%+v)", invitePromotion, tran)
		compErr := workflow.ExecuteActivity(ctx, CompensateFailedInviteGrantActivity, CompensateInviteInput{
			TxnId:         tran.Id,
			TransactionId: tran.TransactionId,
			Source:        tran.Source,
		}).Get(ctx, nil)
		if compErr != nil {
			logx.Errorf("CompensateFailedInviteGrantActivity txn(%d) for missing currency err: %v", tran.Id, compErr)
		}
		return "", lookupErr
	}

	grantArgs := grantPromotionBonusArgs{
		PromTransaction:            tran,
		CompanyId:                  tran.CompanyId,
		Currency:                   currency,
		UserId:                     userId,
		PromotionAmount:            amount,
		PromotionRequireAmountFlow: amount.Mul(*requireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeInvite),
		Promotion:                  &invitePromotion.Promotion,
	}
	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, tran.CompanyId).Get(ctx, &companyBasicInfo)
	if err != nil {
		return "", err
	}
	if companyBasicInfo != nil {
		grantArgs.Timezone = companyBasicInfo.Timezone
		grantArgs.OrderPrefix = companyBasicInfo.OrderPrefix
	}

	var grantResp *cashFlow.GrantPromotionResponse
	grantErr := workflow.ExecuteActivity(ctx, GrantInvitePromotionActivity, tran.Id, grantArgs).Get(ctx, &grantResp)
	if grantErr != nil {
		// activity 自带 10 次重试都没救活 → 走 compensate：
		// soft-delete + status=2 → 还原 user_invitation_stat.disbursed/invitee_disbursed=false
		// 让下一轮 scheduler 跑能重新建 row 重发奖，否则被 Disbursed=true 卡住
		compErr := workflow.ExecuteActivity(ctx, CompensateFailedInviteGrantActivity, CompensateInviteInput{
			TxnId:         tran.Id,
			TransactionId: tran.TransactionId,
			Source:        tran.Source,
		}).Get(ctx, nil)
		if compErr != nil {
			logx.Errorf("CompensateFailedInviteGrantActivity txn(%d) err: %v", tran.Id, compErr)
		}
		return "", grantErr
	}

	return fmt.Sprintf("invite promotion disbursement for user(%d) success", input.UserId), nil
}

// GrantInvitePromotionActivity 邀请送：进 grant 前 UnScoped 读取 txn 做幂等判断，
// status=1 直接合成成功响应（response 丢失场景的 retry 安全），
// status=2 + 软删 拒绝再发（compensate 后不能再重发），
// status=0 走真正的 grant + 翻 1。所有 transient 失败原路返回，让 Temporal RetryPolicy 跑 10 次
func GrantInvitePromotionActivity(ctx context.Context, txnId int64, grantArgs grantPromotionBonusArgs) (*cashFlow.GrantPromotionResponse, error) {
	current, err := svcCtx.Dao.PromotionTransactionDao().GetByIdUnscoped(ctx, txnId)
	if err != nil {
		return nil, errors.Wrapf(err, "GrantInvitePromotionActivity GetByIdUnscoped txn(%d)", txnId)
	}
	if current.DeleteTime > 0 {
		return nil, errors.Errorf("invite txn(%d) already compensated (deleted)", txnId)
	}
	if current.Status != nil && *current.Status == promEnum.PromotionTransactionStatusGranted {
		logx.WithContext(ctx).Infof("GrantInvitePromotionActivity txn(%d) already granted, idempotent skip", txnId)
		return &cashFlow.GrantPromotionResponse{BaseResp: &cashFlow.BaseResponse{Code: svcErr.Success}}, nil
	}

	resp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, grantArgs.ToCashFlowGrantPromotionRequest())
	if err != nil {
		return nil, errors.Wrapf(err, "GrantInvitePromotionActivity GrantPromotion txn(%d)", txnId)
	}
	if resp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GrantInvitePromotionActivity GrantPromotion txn(%d) err(%+v)", txnId, resp.BaseResp)
	}

	if err := svcCtx.Dao.PromotionTransactionDao().UpdateStatusByIds(ctx, []int64{txnId}, promEnum.PromotionTransactionStatusGranted); err != nil {
		return nil, errors.Wrapf(err, "UpdateStatusByIds(granted) failed for invite txn(%d)", txnId)
	}

	logic.PromotionTransactionSync(ctx, svcCtx, *current, svcCtx.Kafka)
	return resp, nil
}

// CompensateInviteInput 邀请送补偿入参；TransactionId 与 Source 用来反解出 user_invitation_stat 那一行
type CompensateInviteInput struct {
	TxnId         int64
	TransactionId string
	Source        int
}

// CompensateFailedInviteGrantActivity 邀请送 grant 终态失败的兜底：
//  1. soft-delete promotion_transaction + status=2 → 让下一次 scheduler 重跑能再插一条新 row
//  2. 根据 Source 反向恢复 user_invitation_stat.disbursed / invitee_disbursed=false，
//     否则 disbursed=true 会被 scheduler 当成"已发奖"跳过，永远不会再发
//
// 若 step1 失败：直接返回 err；若 step2 失败：日志 + 返回 nil（不能让 disbursed 恢复失败把已 soft-delete 的 txn 也回滚）
func CompensateFailedInviteGrantActivity(ctx context.Context, input CompensateInviteInput) error {
	if input.TxnId == 0 {
		return nil
	}
	current, err := svcCtx.Dao.PromotionTransactionDao().GetByIdUnscoped(ctx, input.TxnId)
	if err != nil {
		return errors.Wrapf(err, "CompensateFailedInviteGrantActivity GetByIdUnscoped txn(%d)", input.TxnId)
	}
	if current.DeleteTime > 0 {
		return nil
	}
	if current.Status != nil && *current.Status == promEnum.PromotionTransactionStatusGranted {
		logx.WithContext(ctx).Errorf("CompensateFailedInviteGrantActivity skip granted txn(%d)", input.TxnId)
		return nil
	}

	if err := svcCtx.Dao.PromotionTransactionDao().SoftDeleteAndMarkFailed(ctx, []int64{input.TxnId}); err != nil {
		return errors.Wrapf(err, "CompensateFailedInviteGrantActivity SoftDeleteAndMarkFailed txn(%d)", input.TxnId)
	}

	inviteeId, inviterId, _, _, ok := parseInviteTransactionId(input.TransactionId)
	if !ok {
		// 解析失败：txn 已 soft-delete 但 stat 标志位没回滚 → 留日志由人工恢复，不阻塞
		logx.WithContext(ctx).Errorf("CompensateFailedInviteGrantActivity parseInviteTransactionId failed: %s", input.TransactionId)
		return nil
	}

	isInvitee := input.Source == promEnum.PromotionAwardSourceInvitee
	if err := svcCtx.Dao.UserInvitationStatsDao().RevertDisbursed(ctx, inviteeId, inviterId, isInvitee); err != nil {
		logx.WithContext(ctx).Errorf("CompensateFailedInviteGrantActivity RevertDisbursed inviteeId(%d) inviterId(%d) isInvitee(%v) err: %v", inviteeId, inviterId, isInvitee, err)
		return nil
	}
	return nil
}

// parseInviteTransactionId 反解 invite 的 transaction id 格式 "[inviteeId-inviterId]-recipientId-currency"
// 用于 compensate 时定位需要回滚的 user_invitation_stat row。
// 格式由 scheduledTask/invitePromotion.go getInvitePromotionTransactionId 拼装
func parseInviteTransactionId(s string) (inviteeId, inviterId, recipientId int64, currency string, ok bool) {
	rightBracket := strings.Index(s, "]")
	if rightBracket <= 1 || s[0] != '[' {
		return
	}
	inner := s[1:rightBracket]
	parts := strings.SplitN(inner, "-", 2)
	if len(parts) != 2 {
		return
	}
	a, err1 := strconv.ParseInt(parts[0], 10, 64)
	b, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil {
		return
	}
	// 期望紧跟 "]-"
	rest := s[rightBracket+1:]
	if !strings.HasPrefix(rest, "-") || len(rest) < 2 {
		return
	}
	rest = rest[1:]
	dashIdx := strings.Index(rest, "-")
	if dashIdx <= 0 || dashIdx == len(rest)-1 {
		return
	}
	c, err3 := strconv.ParseInt(rest[:dashIdx], 10, 64)
	if err3 != nil {
		return
	}
	inviteeId, inviterId, recipientId = a, b, c
	currency = rest[dashIdx+1:]
	ok = true
	return
}

func findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion *model.InvitePromotion, conditionId, conditionCurrencyId int64) (*decimal.Decimal, string) {
	var cond *model.InvitePromotionCondition
	var currency string
	for _, condition := range invitePromotion.InvitationPromotionConditionList {
		if condition.Id == conditionId {
			cond = &condition
			break
		}
	}
	if cond == nil {
		return nil, currency
	}
	for _, currencyInfo := range cond.CurrencyAmountInfoList {
		if currencyInfo.Id == conditionCurrencyId {
			currency = currencyInfo.Currency
			break
		}
	}

	return &cond.PromotionRequireAmountFlowMultiplier, currency
}

func GetPromotionTransactionActivity(ctx context.Context, transactionId string) (*model.PromotionTransaction, error) {
	tran, err := svcCtx.Dao.PromotionTransactionDao().Get(ctx, transactionId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return tran, nil
}

func GetCompanyBasicInfoActivity(ctx context.Context, companyId int64) (*system.CompanyBasicInfo, error) {
	companyBasicInfo, err := system.NewSystemClient(svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(ctx, &system.GetCompanyBasicInfoRequest{CompanyId: companyId})
	if err != nil {
		return nil, err
	}
	if companyBasicInfo.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetCompanyBasicInfo err(%+v)", companyBasicInfo.BaseResp)
	}
	return companyBasicInfo.CompanyBasicInfo, nil
}

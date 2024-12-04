package subscriber

import (
	"context"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"time"
)

func (p *MQSubHandler) sumPromotionDailyAmount(ctx context.Context, orderCreateTime, promotionId int64, currency string) (decimal.Decimal, error) {
	y, m, d := time.UnixMilli(orderCreateTime).Date()
	// 订单创建时间的当天零点
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	// 当天零点至次日零点这一天内的优惠发放总额
	sum, err := p.svcCtx.Dao.PromotionTransactionDao().Sum(ctx, model.PromotionTransaction{PromotionId: promotionId, Currency: currency}, today.UnixMilli(), today.Add(time.Hour*24).UnixMilli())
	if err != nil {
		logx.WithContext(ctx).Errorf("SumPromotionTransactionDao err(%+v)", err)
		return sum, err
	}
	return sum, err
}

type grantPromotionBonusArgs struct {
	// 以下字段是必须的
	PromTransaction            *model.PromotionTransaction // 优惠发放的记录，执行发放操作的时候，需要根据这个记录的信息进行发放
	UserId                     int64                       // 发放金额的目标用户
	PromotionAmount            decimal.Decimal             // 发放的金额
	PromotionRequireAmountFlow decimal.Decimal             // 发放的金额对应的流水要求
	PromotionType              int32                       // 活动类型如首存活动、注册活动等
	Promotion                  *model.Promotion            // 由哪一个活动触发了发放
	Currency                   string                      // 发放活动钱包的货币

	// 以下字段是可选的
	sourceOrderId         int64           // 用于记录发放金额的来源订单id，比如首存活动的充值订单id
	CashRequireAmountFlow decimal.Decimal // 活动触发后，可以对现金钱包增加流水要求
}

func (g *grantPromotionBonusArgs) ToCashFlowGrantPromotionRequest() *cashFlow.GrantPromotionRequest {
	gameTypeList := make([]*cashFlow.GameType, 0, len(g.Promotion.GameTypeList))
	for _, gameType := range g.Promotion.GameTypeList {
		gameTypeList = append(gameTypeList, &cashFlow.GameType{
			Type:    gameType.Type,
			SubType: gameType.SubType,
		})
	}
	return &cashFlow.GrantPromotionRequest{
		UserId:   g.UserId,
		Currency: g.Currency,
		PromotionList: []*cashFlow.PromotionInfo{
			{
				WalletType:                 MapPromotionModeToWalletType(g.Promotion.Mode),
				Amount:                     g.PromotionAmount.String(),
				PromotionId:                g.Promotion.Id,
				RequireAmountFlow:          g.PromotionRequireAmountFlow.String(),
				GameTypeList:               gameTypeList,
				MergeDeposit:               false,
				CashExtraRequireAmountFlow: g.CashRequireAmountFlow.String(),
				TransactionId:              g.PromTransaction.GetUniqueKey(),
			},
		},
	}
}

// 发起赠送活动金额的操作，所有活动条件一旦被触发，必须通过此方法进行金额发放
// 需要注意的是，此方法是幂等的，即同一个transactionId只会发放一次
// 如果某个事件触发了多次发放，需要调用方保证transactionId是不同的
func (p *MQSubHandler) grantPromotionBonus(ctx context.Context, params grantPromotionBonusArgs) error {
	req := params.ToCashFlowGrantPromotionRequest()
	resp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, req)
	if err != nil {
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		return errors.Errorf("GrantPromotion req(%+v) err(%+v)", req, resp.BaseResp)
	}
	return nil
}

func (p *MQSubHandler) createPromotionWallet(ctx context.Context, params grantPromotionBonusArgs) error {
	defer utils.LogPanicWithContext(ctx, true)
	req := &finance.CreatePromotionWalletRequest{
		TransactionId: params.PromTransaction.GetUniqueKey(),
		PromotionType: params.PromotionType,
		UserId:        params.UserId,
		CreateWallet: &finance.CreateWallet{
			Currency:               params.Currency,
			Type:                   finance.WalletType_Promotion,
			Amount:                 params.PromotionAmount.String(),
			TotalRequireAmountFlow: params.PromotionRequireAmountFlow.String(),
			GameTypeList:           make([]*finance.GameTypeCreate, 0, len(params.Promotion.GameTypeList)),
		},
	}
	for _, gameType := range params.Promotion.GameTypeList {
		req.CreateWallet.GameTypeList = append(req.CreateWallet.GameTypeList, &finance.GameTypeCreate{
			Type:    gameType.Type,
			SubType: gameType.SubType,
		})
	}
	resp, err := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn()).CreatePromotionWallet(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("CreatePromotionWallet err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("CreatePromotionWallet err(%+v)", resp.BaseResp)
		return errors.Errorf("CreatePromotionWallet err(%+v)", resp.BaseResp)
	}
	logx.WithContext(ctx).Infof("CreatePromotionWallet succeed, transactionId: %v", req.TransactionId)
	return nil
}

func (p *MQSubHandler) createPromotionOrder(ctx context.Context, params grantPromotionBonusArgs) error {
	defer utils.LogPanicWithContext(ctx, true)
	req := &cashFlow.CreatePromotionOrderRequest{
		UserId:                params.UserId,
		OrderId:               params.sourceOrderId,
		Amount:                params.PromotionAmount.String(),
		MerchantUniqueOrderId: params.PromTransaction.GetUniqueKey(),
		RequireAmountFlow:     params.PromotionRequireAmountFlow.String(),
		PromotionType:         params.PromotionType,
		Currency:              params.Currency,
	}
	resp, err := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn()).CreatePromotionOrder(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("CreatePromotionOrder err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("CreatePromotionOrder err(%+v)", resp.BaseResp)
		return errors.Errorf("CreatePromotionOrder err(%+v)", resp.BaseResp)
	}
	logx.WithContext(ctx).Infof("CreatePromotionOrder succeed, transactionId: %v", req.MerchantUniqueOrderId)
	return nil
}

func (p *MQSubHandler) addCashWalletRequireAmountFlow(ctx context.Context, params grantPromotionBonusArgs) error {
	defer utils.LogPanicWithContext(ctx, true)
	if params.CashRequireAmountFlow.IsZero() {
		return nil
	}
	req := &finance.AddCashWalletRequireAmountFlowRequest{
		IdempotentId:      params.PromTransaction.GetUniqueKey(),
		UserId:            params.UserId,
		Currency:          params.Currency,
		RequireAmountFlow: params.CashRequireAmountFlow.String(),
		TransactionId:     params.PromTransaction.GetUniqueKey(),
	}
	resp, err := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn()).AddCashWalletRequireAmountFlow(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("AddCashWalletRequireAmountFlow err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("AddCashWalletRequireAmountFlow err(%+v)", resp.BaseResp)
		return errors.Errorf("AddCashWalletRequireAmountFlow err(%+v)", resp.BaseResp)
	}
	logx.WithContext(ctx).Infof("AddCashWalletRequireAmountFlow succeed, transactionId: %v", req.TransactionId)
	return nil
}

type PromotionDisbursementSync struct {
	TransactionId string `json:"transactionId"`
	UserId        int64  `json:"userId"`
}

func MapPromotionModeToWalletType(mode promotion.PromotionMode) cashFlow.WalletType {
	switch mode {
	case promotion.PromotionMode_PromotionModeCash:
		return cashFlow.WalletType_WalletTypeCash
	case promotion.PromotionMode_PromotionModeGame:
		return cashFlow.WalletType_WalletTypePromotion
	default:
		return cashFlow.WalletType_WalletTypeUnknown
	}
}

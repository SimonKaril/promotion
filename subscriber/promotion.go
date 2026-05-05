package subscriber

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

func (m *MQSubHandler) sumPromotionDailyAmount(ctx context.Context, orderCreateTime, promotionId int64, currency string) (decimal.Decimal, error) {
	y, p, d := time.UnixMilli(orderCreateTime).Date()
	// 订单创建时间的当天零点
	today := time.Date(y, p, d, 0, 0, 0, 0, time.UTC)
	// 当天零点至次日零点这一天内的优惠发放总额
	sum, err := m.svcCtx.Dao.PromotionTransactionDao().Sum(ctx, model.PromotionTransaction{PromotionId: promotionId, Currency: currency}, today.UnixMilli(), today.Add(time.Hour*24).UnixMilli())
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
	CompanyId                  int64                       // 用户所属公司
	PromotionAmount            decimal.Decimal             // 发放的金额
	PromotionRequireAmountFlow decimal.Decimal             // 发放的金额对应的流水要求
	PromotionType              int32                       // 活动类型如首存活动、注册活动等
	Promotion                  *model.Promotion            // 由哪一个活动触发了发放
	Currency                   string                      // 发放活动钱包的货币
	Timezone                   string                      // 用户时区
	OrderPrefix                string                      // 订单前缀

	// 以下字段是可选的
	sourceOrderId         int64           // 用于记录发放金额的来源订单id，比如首存活动的充值订单id
	CashRequireAmountFlow decimal.Decimal // 活动触发后，可以对现金钱包增加流水要求
}

func (g *grantPromotionBonusArgs) ToCashFlowGrantPromotionRequest() *cashFlow.GrantPromotionRequest {
	gameTypeList := make([]*cashFlow.GameType, 0, len(g.Promotion.GameTypeList))
	for _, gameType := range g.Promotion.GameTypeList {
		gameTypeList = append(gameTypeList, &cashFlow.GameType{
			GameCategoryKey: gameType.CategoryKey,
			GameTypeKey:     gameType.GameTypeKey,
		})
	}
	return &cashFlow.GrantPromotionRequest{
		CompanyId: g.CompanyId,
		UserId:    g.UserId,
		Currency:  g.Currency,
		PromotionList: []*cashFlow.PromotionInfo{
			{
				WalletType:                 MapPromotionModeToWalletType(g.Promotion.Mode),
				Amount:                     g.PromotionAmount.String(),
				PromotionId:                g.Promotion.Id,
				RequireAmountFlow:          g.PromotionRequireAmountFlow.String(),
				GameTypeList:               gameTypeList,
				MergeDeposit:               false,
				CashExtraRequireAmountFlow: g.CashRequireAmountFlow.String(),
				TransactionId:              g.PromTransaction.GetNewUniqueKeyWithPrefix(g.OrderPrefix, g.Timezone),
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

// 解决循环引用问题，将该结构体放到mq包
//type PromotionDisbursementSync struct {
//	TransactionId string `json:"transactionId"`
//	UserId        int64  `json:"userId"`
//}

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

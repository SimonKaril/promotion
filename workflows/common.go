package workflows

import (
	"context"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/worker"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
)

var (
	svcCtx *svc.ServiceContext
)

func Init(svc *svc.ServiceContext) worker.Worker {
	svcCtx = svc

	w := worker.New(svc.TemporalCli, RegisterPromotionWorkflowTaskQueue, worker.Options{})

	// This worker hosts both Workflow and Activity functions.
	w.RegisterWorkflow(RegisterPromotionWorkflow)
	w.RegisterActivity(GetUser)
	w.RegisterActivity(GetRegisterPromotionActivity)
	w.RegisterActivity(CreatePromotionTransactionActivity)
	w.RegisterActivity(GrantPromotionBonusActivity)

	// Start listening to the Task Queue.
	err := w.Start()
	if err != nil {
		logx.Errorf("unable to start Worker (%+v)", err)
		panic(0)
	}

	return w
}

func CreatePromotionTransactionActivity(ctx context.Context, promTrans *model.PromotionTransaction) error {
	err := svcCtx.Dao.PromotionTransactionDao().Create(ctx, promTrans)
	if err != nil && !utils.IsDuplicateKeyError(err) {
		return err
	}

	return nil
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
				TransactionId:              g.PromTransaction.GetNewUniqueKey(),
			},
		},
	}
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

func GrantPromotionBonusActivity(ctx context.Context, args grantPromotionBonusArgs) error {
	req := args.ToCashFlowGrantPromotionRequest()
	resp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, req)
	if err != nil {
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		return errors.Errorf("GrantPromotion req(%+v) err(%+v)", req, resp.BaseResp)
	}
	return nil
}

package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/userGroup"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/promEnum"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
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

func Init(svc *svc.ServiceContext) []worker.Worker {
	svcCtx = svc

	workers := make([]worker.Worker, 0)

	registerPromW := worker.New(svc.TemporalCli, RegisterPromotionWorkflowTaskQueue, worker.Options{})
	workers = append(workers, registerPromW)

	registerPromW.RegisterWorkflow(RegisterPromotionWorkflow)
	registerPromW.RegisterActivity(GetUserActivity)
	registerPromW.RegisterActivity(GetUserBankTypeActivity)
	registerPromW.RegisterActivity(GetRegisterPromotionActivity)
	registerPromW.RegisterActivity(CreatePromotionTransactionActivity)
	registerPromW.RegisterActivity(GrantPromotionBonusActivity)
	registerPromW.RegisterActivity(GetCompanyBasicInfoActivity)

	depositPromW := worker.New(svc.TemporalCli, DepositPromotionWorkflowTaskQueue, worker.Options{})
	workers = append(workers, depositPromW)

	depositPromW.RegisterWorkflow(DepositPromotionWorkflow)
	depositPromW.RegisterActivity(GetUserActivity)
	depositPromW.RegisterActivity(GetUserBankTypeActivity)
	depositPromW.RegisterActivity(GrantPromotionBonusActivity)
	depositPromW.RegisterActivity(ListAvailableDepositPromotionActivity)
	depositPromW.RegisterActivity(ApplyEligiblePromotionsActivity)
	depositPromW.RegisterActivity(SumAmountForUserDepositActivity)
	depositPromW.RegisterActivity(GetCompanyBasicInfoActivity)

	invitePromW := worker.New(svc.TemporalCli, InvitePromotionWorkflowTaskQueue, worker.Options{})
	workers = append(workers, invitePromW)

	invitePromW.RegisterWorkflow(InvitePromotionWorkflow)
	invitePromW.RegisterActivity(GetUserActivity)
	invitePromW.RegisterActivity(GetUserInvitationDetailActivity)
	invitePromW.RegisterActivity(ListInvitePromotionActivity)
	invitePromW.RegisterActivity(CreateUserInvitationStatActivity)
	invitePromW.RegisterActivity(GetCompanyBasicInfoActivity)

	invitePromDisW := worker.New(svc.TemporalCli, InvitePromotionDisbursementWorkflowTaskQueue, worker.Options{})
	workers = append(workers, invitePromDisW)

	invitePromDisW.RegisterWorkflow(InvitePromotionDisbursementWorkflow)
	invitePromDisW.RegisterActivity(GetPromotionTransactionActivity)
	invitePromDisW.RegisterActivity(GrantPromotionBonusActivity)
	invitePromDisW.RegisterActivity(GrantInvitePromotionActivity)
	invitePromDisW.RegisterActivity(CompensateFailedInviteGrantActivity)
	invitePromDisW.RegisterActivity(GetCompanyBasicInfoActivity)

	luckyWheelPromW := worker.New(svc.TemporalCli, LuckyWheelPromotionWorkflowTaskQueue, worker.Options{})
	workers = append(workers, luckyWheelPromW)

	luckyWheelPromW.RegisterWorkflow(LuckyWheelPromotionWorkflow)
	luckyWheelPromW.RegisterActivity(GetUserActivity)
	//luckyWheelPromW.RegisterActivity(GetUserBankTypeActivity)
	luckyWheelPromW.RegisterActivity(GetAvailableLuckyWheelPromotionActivity)
	luckyWheelPromW.RegisterActivity(GetUserJoinedRecord)
	luckyWheelPromW.RegisterActivity(ListUserWalletActivity)
	luckyWheelPromW.RegisterActivity(SumAmountForUserDepositActivity)
	luckyWheelPromW.RegisterActivity(SumUserAmountFlowActivity)
	luckyWheelPromW.RegisterActivity(GetUserWithdrawFlowActivity)
	luckyWheelPromW.RegisterActivity(ProcessLuckyWheelPromotionActivity)
	luckyWheelPromW.RegisterActivity(GetCompanyBasicInfoActivity)

	luckyWheelPromDisW := worker.New(svc.TemporalCli, LuckyWheelPromotionDisbursementWorkflowTaskQueue, worker.Options{})
	workers = append(workers, luckyWheelPromDisW)

	luckyWheelPromDisW.RegisterWorkflow(LuckyWheelPromotionDisbursementWorkflow)
	luckyWheelPromDisW.RegisterActivity(GetPromotionTransactionActivity)
	luckyWheelPromDisW.RegisterActivity(GetLuckyWheelPromotion)
	luckyWheelPromDisW.RegisterActivity(GetLuckyWheelPromotionAwardPrize)
	luckyWheelPromDisW.RegisterActivity(GrantPromotionBonusActivity)
	luckyWheelPromDisW.RegisterActivity(GrantLuckyWheelPromotionActivity)
	luckyWheelPromDisW.RegisterActivity(CompensateFailedLuckyWheelGrantActivity)
	luckyWheelPromDisW.RegisterActivity(GetCompanyBasicInfoActivity)

	signInDisW := worker.New(svc.TemporalCli, SignInPromotionDisbursementWorkflowTaskQueue, worker.Options{})
	workers = append(workers, signInDisW)

	signInDisW.RegisterWorkflow(SignInPromotionDisbursementWorkflow)
	signInDisW.RegisterActivity(GetPromotion)
	signInDisW.RegisterActivity(GetUserActivity)
	signInDisW.RegisterActivity(GetUserBankTypeActivity)
	signInDisW.RegisterActivity(grantUserReward)
	signInDisW.RegisterActivity(GetCompanyBasicInfoActivity)

	return workers
}

func CreatePromotionTransactionActivity(ctx context.Context, promTrans *model.PromotionTransaction) error {
	err := svcCtx.Dao.PromotionTransactionDao().Create(ctx, promTrans)
	if err != nil && !utils.IsDuplicateKeyError(err) {
		return err
	}
	logic.PromotionTransactionSync(ctx, svcCtx, *promTrans, svcCtx.Kafka)
	return nil
}

type grantPromotionBonusArgs struct {
	// 以下字段是必须的
	PromTransaction            *model.PromotionTransaction // 优惠发放的记录，执行发放操作的时候，需要根据这个记录的信息进行发放
	CompanyId                  int64                       // 用户所属公司
	UserId                     int64                       // 发放金额的目标用户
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
		UserId:    g.UserId,
		Currency:  g.Currency,
		CompanyId: g.CompanyId,
		PromotionList: []*cashFlow.PromotionInfo{
			{
				WalletType:                 MapPromotionModeToWalletType(g.Promotion.Mode),
				Amount:                     g.PromotionAmount.String(),
				PromotionId:                g.Promotion.Id,
				RequireAmountFlow:          g.PromotionRequireAmountFlow.String(),
				GameTypeList:               gameTypeList,
				MergeDeposit:               false,
				CashExtraRequireAmountFlow: g.CashRequireAmountFlow.String(),
				TransactionId:              g.PromTransaction.NewUniqueKey,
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

func GrantPromotionBonusActivity(ctx context.Context, req *cashFlow.GrantPromotionRequest) (*cashFlow.GrantPromotionResponse, error) {
	resp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).GrantPromotion(ctx, req)
	if err != nil {
		return nil, errors.Errorf("GrantPromotion err(%+v)", err)
	}
	if resp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GrantPromotion err(%+v)", resp.BaseResp)
	}
	return resp, nil
}

func GetUserActivity(ctx context.Context, userId int64) (*users.User, error) {
	resp, err := users.NewUsersClient(svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil {
		return nil, errors.Errorf("GetUserInfoByUserId err(%+v)", err)
	}
	if resp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetUserInfoByUserId err(%+v)", resp.BaseResp)
	}

	return resp.User, nil
}

func SumAmountForUserDepositActivity(ctx context.Context, req *cashFlow.SumAmountForUserDepositRequest) (decimal.Decimal, error) {
	sumResp, err := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn()).SumAmountForUserDeposit(ctx, req)
	if err != nil {
		return decimal.Decimal{}, errors.Errorf("SumAmountForUserDeposit err(%+v)", err)
	}
	if sumResp.BaseResp.Code != svcErr.Success {
		return decimal.Decimal{}, errors.Errorf("SumAmountForUserDeposit err(%+v)", sumResp.BaseResp)
	}

	sum, err := decimal.NewFromString(sumResp.Sum)
	if err != nil {
		return decimal.Decimal{}, errors.Errorf("SumAmountForUserDeposit invalid resp (%+v)", sumResp)
	}

	return sum, nil
}

func ListPromotionTransactionActivity(ctx context.Context, where model.PromotionTransaction, start, end int64) ([]model.PromotionTransaction, error) {
	return svcCtx.Dao.PromotionTransactionDao().List(ctx, where, start, end)
}

func GetUserBankTypeActivity(ctx context.Context, userId, companyId int64) ([]string, error) {
	memberBankTypeReq := &userGroup.GetMemberBankTypeRequest{
		CompanyId:  companyId,
		UserId:     userId,
		WithConfig: true,
	}
	memberBankTypeResponse, err := userGroup.NewBankTypeClient(svcCtx.UserGroupCli.Conn()).GetMemberBankType(ctx, memberBankTypeReq)
	if err != nil {
		return nil, err
	}
	if memberBankTypeResponse.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetUserBankTypeActivity err(%+v)", memberBankTypeResponse.BaseResp)
	}

	return []string{memberBankTypeResponse.MemberBankType.MemberBankType.CurrentType}, nil
}

func ToParentPromotionSlice[T types.ParentPromotion](items []T) []types.ParentPromotion {
	result := make([]types.ParentPromotion, len(items))
	for i, v := range items {
		result[i] = v
	}
	return result
}

func ToConcreteSlice[T types.ParentPromotion](items []types.ParentPromotion) []T {
	result := make([]T, 0, len(items))
	for _, v := range items {
		if concrete, ok := v.(T); ok {
			result = append(result, concrete)
		}
	}
	return result
}

func validPromotionByUserBankType(userBank []string, promotions []types.ParentPromotion) []types.ParentPromotion {
	userBankSet := utils.UniqueSet(userBank)

	tempPromotions := make([]types.ParentPromotion, 0, len(promotions))
	for _, p := range promotions {
		if len(p.GetPromotion().BankTypeList) == 0 {
			p := p
			tempPromotions = append(tempPromotions, p)
			continue
		}
		for _, bank := range p.GetPromotion().BankTypeList {
			if _, ok := userBankSet[bank]; !ok {
				continue
			}
			p := p
			tempPromotions = append(tempPromotions, p)
			break
		}
	}

	return tempPromotions
}

func validPromotionByUserMemberType(memberType int32, promotions []types.ParentPromotion) []types.ParentPromotion {
	tempPromotions := make([]types.ParentPromotion, 0, len(promotions))
	for _, p := range promotions {
		memberTypes := instrument.DecodeUserTypes(p.GetPromotion().MemberType)
		if len(memberTypes) == 0 {
			p := p
			tempPromotions = append(tempPromotions, p)
			continue
		}
		if !utils.SliceHas(memberTypes, memberType) {
			continue
		}
		p := p
		tempPromotions = append(tempPromotions, p)
	}

	return tempPromotions
}

type PromotionReward struct {
	PromotionMode          promotion.PromotionMode
	Amount                 decimal.Decimal
	PromotionId            int64
	BonusRequireAmountFlow decimal.Decimal
	GameTypeList           []model.GameType
	MergeOrderAmount       bool
	ExtraRequireAmountFlow decimal.Decimal
	TransactionId          string
	ConditionId            int64
	ConditionCurrencyId    int64
	UserId                 int64
	Currency               string
	PromotionKey           int32
	UserJoinRecord         *model.UserJoinRecord
}

func (r *PromotionReward) ToCashFlowPromotionInfo() *cashFlow.PromotionInfo {
	gameTypes := make([]*cashFlow.GameType, 0, len(r.GameTypeList))
	for _, t := range r.GameTypeList {
		gameTypes = append(gameTypes, &cashFlow.GameType{
			GameCategoryKey: t.CategoryKey,
			GameTypeKey:     t.GameTypeKey,
		})
	}
	return &cashFlow.PromotionInfo{
		WalletType:                 r.PromotionModeToWalletType(),
		Amount:                     r.Amount.String(),
		PromotionId:                r.PromotionId,
		RequireAmountFlow:          r.BonusRequireAmountFlow.String(),
		GameTypeList:               gameTypes,
		MergeDeposit:               r.MergeOrderAmount,
		CashExtraRequireAmountFlow: r.ExtraRequireAmountFlow.String(),
	}
}

func (r *PromotionReward) PromotionModeToWalletType() cashFlow.WalletType {
	return MapPromotionModeToWalletType(r.PromotionMode)
}

func (r *PromotionReward) ToPromotionTransaction() *model.PromotionTransaction {
	return &model.PromotionTransaction{
		TransactionId:       r.TransactionId,
		PromotionId:         r.PromotionId,
		ConditionId:         r.ConditionId,
		ConditionCurrencyId: r.ConditionCurrencyId,
		UserId:              r.UserId,
		Amount:              r.Amount,
		Currency:            r.Currency,
		Key:                 r.PromotionKey,
	}
}

func resolveGrantParams(rewards []PromotionReward, order *mqMsg.DepositOrder, timezone string, orderPrefix string) ([]*model.PromotionTransaction, []*model.UserJoinRecord, *cashFlow.GrantPromotionRequest) {
	transactions := make([]*model.PromotionTransaction, 0, len(rewards))
	userJoinRecords := make([]*model.UserJoinRecord, 0, len(rewards))
	promotionInfoList := make([]*cashFlow.PromotionInfo, 0, len(rewards))
	for _, reward := range rewards {
		if reward.UserJoinRecord != nil {
			reward.UserJoinRecord.CompleteTime = order.CreateTime
			userJoinRecords = append(userJoinRecords, reward.UserJoinRecord)
		}
		// 无效金额和不需要记录交易情况（比如只是记录活动参与）直接返回nil
		if reward.Amount.IsZero() {
			continue
		}
		txn := reward.ToPromotionTransaction()
		newUniqueKey := txn.GetNewUniqueKeyWithPrefix(orderPrefix, timezone)
		txn.NewUniqueKey = newUniqueKey
		transactions = append(transactions, txn)
		promotionInfo := reward.ToCashFlowPromotionInfo()
		promotionInfo.TransactionId = newUniqueKey
		promotionInfoList = append(promotionInfoList, promotionInfo)
	}
	req := &cashFlow.GrantPromotionRequest{
		MerchantUniqueOrderId: order.MerchantUniqueOrderId,
		Currency:              order.Currency,
		UserId:                order.UserId,
		PromotionList:         promotionInfoList,
		CompanyId:             order.CompanyId,
	}
	return transactions, userJoinRecords, req
}

func ListUserWalletActivity(ctx context.Context, req *finance.ListUserWalletRequest) (wallets []*finance.Wallet, err error) {
	financeClient := finance.NewFinanceClient(svcCtx.FinanceCli.Conn())
	resp, err := financeClient.ListUserWallet(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("finance.BatchListUserWallet rpc failed: %v", resp.BaseResp)
	}
	if len(resp.WalletList) == 0 {
		return nil, errors.Errorf("finance.BatchListUserWallet can't find user wallet, req: %+v", req)
	}
	return resp.WalletList, nil
}

func SumUserAmountFlowActivity(ctx context.Context, req *finance.SumUserAmountFlowRequest) (result decimal.Decimal, err error) {
	financeClient := finance.NewFinanceClient(svcCtx.FinanceCli.Conn())
	sumAmountFlow, err := financeClient.SumUserAmountFlow(ctx, req)
	if err != nil {
		return decimal.Decimal{}, err
	}
	if sumAmountFlow == nil || sumAmountFlow.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("finance.SumUserAmountFlow rpc failed: %v", err)
		return decimal.Decimal{}, errors.Errorf("finance.SumUserAmountFlow rpc failed: %v", sumAmountFlow.BaseResp)
	}

	amount, err := decimal.NewFromString(sumAmountFlow.TotalAmountFlow)
	if err != nil {
		return decimal.Decimal{}, errors.Errorf("sumAmountFlow.TotalAmountFlow to decimal err: %v", err)
	}

	return amount, nil
}

func GetLuckyWheelPromotionWorkflowId(userId, createTime int64, currency string) string {
	return fmt.Sprintf(LuckyWheelPromotionWorkflowID, userId, currency, createTime)
}

func GetLuckyWheelPromotionDisbursementWorkflowId(userId int64, transactionId string) string {
	return fmt.Sprintf(LuckyWheelPromotionDisbursementWorkflowID, userId, transactionId)
}

func GetRegisterPromotionWorkflowId(userId, createTime int64) string {
	return fmt.Sprintf(RegisterPromotionWorkflowID, userId, createTime)
}

func GetDepositPromotionWorkflowId(userId, createTime int64, currency string) string {
	return fmt.Sprintf(DepositPromotionWorkflowID, userId, currency, createTime)
}

func GetInvitePromotionDisbursementWorkflowId(userId int64, transactionId string) string {
	return fmt.Sprintf(InvitePromotionDisbursementWorkflowID, userId, transactionId)
}

func GetInvitePromotionRegisterWorkflowId(userId int64) string {
	return fmt.Sprintf(InvitePromotionWorkflowID, userId)
}

func GetSignInPromotionDisbursementWorkflowId(userId, id int64) string {
	return fmt.Sprintf(SignInPromotionDisbursementWorkflowID, userId, id)
}

func GetDepositPromotionTraceId(userId, createTime int64, currency string) string {
	return fmt.Sprintf(DepositPromotionTraceID, userId, currency, createTime)
}

func GetLuckyWheelPromotionTraceId(userId, createTime int64, currency string) string {
	return fmt.Sprintf(LuckyWheelPromotionTraceID, userId, currency, createTime)
}

func GetTraceCtxFromTraceId(traceId string) context.Context {
	return logx.ContextWithFields(context.Background(), logx.LogField{Key: "trace", Value: traceId})
}

func GetPromotion(ctx context.Context, promotionId int64) (*model.Promotion, error) {
	prom, err := svcCtx.Dao.PromotionDao().GetByModel(ctx, &model.Promotion{Id: promotionId}, db.UnScoped())
	if err != nil {
		logx.WithContext(ctx).Errorf("get prom err(%+v)", err)
		return nil, err
	}

	return prom, nil
}

func CommonLock(ctx context.Context, lockKey string) (*redis.RedisLock, error) {
	lock := svcCtx.RDLSource.CommonLock(lockKey)
	ok, err := dao.TryAcquireRDL(ctx, lock, 2*time.Second)
	if err != nil {
		logx.WithContext(ctx).Errorf("apply promotion CommonLock err: %+v", err)
		return nil, err
	}
	if !ok {
		return nil, errors.New("acquire CommonLock failed")
	}

	return lock, nil
}

func getUserMemberType(user *users.User) int32 {
	if user.AgentId == user.CompanyId {
		return promEnum.DirectMember
	}

	return promEnum.AgentMember
}

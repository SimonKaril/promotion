package logic

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"git.168tzi.com/cash/common/constant"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc/metadata"
)

func packageBaseResponse(code int32, msg string) *promotion.BaseResponse {
	return &promotion.BaseResponse{
		Code:    code,
		Message: msg,
	}
}

func successResp() *promotion.BaseResponse {
	return &promotion.BaseResponse{
		Code:    svcErr.Success,
		Message: svcErr.SuccessTxt,
	}
}

func paginationCheck(in *promotion.Pagination) *promotion.Pagination {
	if in == nil {
		return &promotion.Pagination{
			Page:     1,
			PageSize: 10,
		}
	}

	if in.Page <= 0 {
		in.Page = 1
	}
	if in.PageSize <= 0 {
		in.PageSize = 10
	} else if in.PageSize > 100 {
		in.PageSize = 100
	}
	return in
}

func pageTo(pg *promotion.Pagination) (offset, limit int) {
	limit = int(pg.PageSize)
	offset = limit * int(pg.Page-1)
	return
}

func createPromotionWallet(ctx context.Context, financeCli zrpc.Client, transactionId string, userId int64, promotionAmount, promotionRequireAmountFlow decimal.Decimal, promotion *model.Promotion, promotionType promotion.PromotionType) error {
	req := &finance.CreatePromotionWalletRequest{
		TransactionId: transactionId,
		PromotionType: int32(promotionType),
		UserId:        userId,
		CreateWallet: &finance.CreateWallet{
			Currency:               promotion.CurrencyCode,
			Type:                   finance.WalletType_Promotion,
			Amount:                 promotionAmount.String(),
			TotalRequireAmountFlow: promotionRequireAmountFlow.String(),
			GameTypeList:           make([]*finance.GameTypeCreate, 0, len(promotion.GameTypeList)),
		},
	}
	for _, gameType := range promotion.GameTypeList {
		req.CreateWallet.GameTypeList = append(req.CreateWallet.GameTypeList, &finance.GameTypeCreate{
			Type:    gameType.Type,
			SubType: gameType.SubType,
		})
	}
	resp, err := finance.NewFinanceClient(financeCli.Conn()).CreatePromotionWallet(ctx, req)
	if err != nil {
		logx.Errorf("CreatePromotionWallet err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.Errorf("CreatePromotionWallet err(%+v)", resp.BaseResp)
		return errors.Errorf("CreatePromotionWallet err(%+v)", resp.BaseResp)
	}
	return nil
}

func createPromotionOrder(ctx context.Context, cashFlowCli zrpc.Client, userId, orderId, depositConfigId int64, promotionType int32, currency, transactionId string, promotionAmount, promotionRequireAmountFlow decimal.Decimal) error {
	resp, err := cashFlow.NewCashFlowClient(cashFlowCli.Conn()).CreatePromotionOrder(ctx, &cashFlow.CreatePromotionOrderRequest{
		UserId:                userId,
		OrderId:               orderId,
		DepositConfigId:       depositConfigId,
		Amount:                promotionAmount.String(),
		MerchantUniqueOrderId: transactionId,
		RequireAmountFlow:     promotionRequireAmountFlow.String(),
		PromotionType:         promotionType,
		Currency:              currency,
	})
	if err != nil {
		logx.Errorf("CreatePromotionOrder err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.Errorf("CreatePromotionOrder err(%+v)", resp.BaseResp)
		return errors.Errorf("CreatePromotionOrder err(%+v)", resp.BaseResp)
	}
	return nil
}

func savePromotionTransaction(ctx context.Context, dao db.DaoManager, transactionId string, promotionId, conditionId, userId, orderCreateTime int64, promotionAmount decimal.Decimal) error {
	err := dao.PromotionTransactionDao().Create(ctx, &model.PromotionTransaction{
		TransactionId: transactionId,
		PromotionId:   promotionId,
		ConditionId:   conditionId,
		UserId:        userId,
		Amount:        promotionAmount,
		// 这里必须使用订单创建时间来设置，否则将会导致优惠发放相关的计算存在误差
		CreateTime: orderCreateTime,
	})
	if err != nil {
		if utils.IsDuplicateKeyError(err) {
			return nil
		}
		logx.Errorf("SavePromotionTransaction err(%+v)", err)
		return err
	}
	return err
}

func GetStartAndEndOfTodayUTC() (int64, int64) {
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, time.UTC).UnixMilli()
	return start, end
}

type logInfo struct {
	ctx               context.Context
	bk                broker.Broker
	firstModule       string
	secondModule      string
	actionType        string
	actionContent     string
	originJson        []byte
	updatedJson       []byte
	crrRpcApi         string
	downStreamRpcApis []string
}

func (l *logInfo) recordOperationLog(targetID int64) {
	md, ok := metadata.FromIncomingContext(l.ctx)
	if !ok {
		logx.WithContext(l.ctx).Errorf("recordOperationLog get metadata error! in(%+v)", l.ctx)
		return
	}
	var (
		opIdStr  = md[constant.OperatorID]
		opIP     = md[constant.OperatorIP]
		httpPath = md[constant.HttpPath]
		traceId  = md[constant.TraceID]
	)

	if len(opIdStr) == 0 || len(opIP) == 0 || len(httpPath) == 0 || len(traceId) == 0 {
		logx.WithContext(l.ctx).Errorf("recordOperationLog get metadata error! in(%+v)", md)
		return
	}

	opID, err := strconv.ParseInt(opIdStr[0], 10, 64)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("recordOperationLog parse operator id error! in(%+v)", opIdStr)
		return
	}

	return // todo: remove this line

	go func() {
		logMsg := &mqMsg.OpsLogInfoMessage{
			OperatorId:        opID,
			OperatorIP:        opIP[0],
			TargetId:          targetID,
			FirstModule:       l.firstModule,
			SecondModule:      l.secondModule,
			ActionType:        l.actionType,
			ActionContent:     l.actionContent,
			Original:          l.originJson,
			Updated:           l.updatedJson,
			OperationTime:     time.Now().UnixMilli(),
			HttpPath:          httpPath[0],
			TraceId:           traceId[0],
			CurrentRpcApi:     l.crrRpcApi,
			DownStreamRpcApis: l.downStreamRpcApis,
		}
		bytes, _ := json.Marshal(logMsg)
		if err := l.bk.Publish(mqMsg.TopicOperationLog, &broker.Message{Body: bytes}); err != nil {
			logx.WithContext(l.ctx).Errorf("AlterSystemInfo publish kafka error! in(%+v) err(%+v)", logMsg, err)
		}
	}()
}

package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"

	"github.com/zeromicro/go-zero/core/logx"
)

type RecordUserInitialWithdrawAmountFlowLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRecordUserInitialWithdrawAmountFlowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecordUserInitialWithdrawAmountFlowLogic {
	return &RecordUserInitialWithdrawAmountFlowLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RecordUserInitialWithdrawAmountFlowLogic) RecordUserInitialWithdrawAmountFlow(in *promotion.RecordUserInitialWithdrawAmountFlowRequest) (*promotion.BaseResponse, error) {
	baseResp := successResp()

	amountFlow, err := decimal.NewFromString(in.AmountFLow)
	if err != nil {
		baseResp.Code = svcErr.SvcErrorParam
		baseResp.Message = svcErr.ErrorParamTxt
		return baseResp, nil
	}

	err = l.svcCtx.Dao.UserAmountFlowDao().Save(l.ctx, &model.UserAmountFlow{
		UserId:             in.UserId,
		PromotionId:        in.PromotionId,
		Currency:           in.Currency,
		WithdrawAmountFlow: amountFlow,
	})
	if err != nil && !utils.IsDuplicateKeyError(err) {
		baseResp.Code = svcErr.SvcErrorMysql
		baseResp.Message = svcErr.ErrorMysqlTxt
		return baseResp, nil
	}

	return baseResp, nil
}

package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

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
	exactlyAmountFlow, err := decimal.NewFromString(in.ExactlyAmountFlow)
	if err != nil {
		baseResp.Code = svcErr.SvcErrorParam
		baseResp.Message = svcErr.ErrorParamTxt
		return baseResp, nil
	}

	userAmountFlow, err := l.svcCtx.Dao.UserAmountFlowDao().GetByModel(l.ctx, &model.UserAmountFlow{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		l.Errorf("UserAmountFlowDao.GetByModel error: %v", err)
		baseResp.Code = svcErr.SvcErrorMysql
		baseResp.Message = svcErr.ErrorMysqlTxt
		return baseResp, nil
	}
	//记录初始提款尚欠流水和初始累计流水的时刻有三个
	//1. 调用list转盘活动接口 2. 在后端管理系统点击 超链接 3. 活动开始后符合条件的用户充值或下注
	if userAmountFlow.Id != 0 {
		return baseResp, nil
	}

	userAmountFlow.UserId = in.UserId
	userAmountFlow.PromotionId = in.PromotionId
	userAmountFlow.Currency = in.Currency
	userAmountFlow.WithdrawAmountFlow = decimal.Zero.Sub(amountFlow)
	userAmountFlow.PromotionAmountFlow = decimal.Zero.Sub(exactlyAmountFlow)
	err = l.svcCtx.Dao.UserAmountFlowDao().Save(l.ctx, userAmountFlow)
	if err != nil && !utils.IsDuplicateKeyError(err) {
		baseResp.Code = svcErr.SvcErrorMysql
		baseResp.Message = svcErr.ErrorMysqlTxt
		return baseResp, nil
	}

	return baseResp, nil
}

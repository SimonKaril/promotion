package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserPromotionAmountFlowLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserPromotionAmountFlowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserPromotionAmountFlowLogic {
	return &GetUserPromotionAmountFlowLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserPromotionAmountFlowLogic) GetUserPromotionAmountFlow(in *promotion.GetUserPromotionAmountFlowRequest) (*promotion.GetUserPromotionAmountFlowResponse, error) {
	res := &promotion.GetUserPromotionAmountFlowResponse{BaseResp: successResp()}

	userAmountFlow, err := l.svcCtx.Dao.UserAmountFlowDao().GetByModel(l.ctx, &model.UserAmountFlow{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil {
		l.Errorf("UserAmountFlowDao.ListByUserId error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Currency = userAmountFlow.Currency
	res.WithdrawTotalAmountFlow = userAmountFlow.WithdrawAmountFlow.String()
	res.TotalAmountFLow = userAmountFlow.PromotionAmountFlow.Add(userAmountFlow.WithdrawAmountFlow).String()
	res.Id = userAmountFlow.Id
	res.DepositTotalAmount = "0"
	res.PromotionId = userAmountFlow.PromotionId

	return res, nil
}

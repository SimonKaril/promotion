package logic

import (
	"context"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserPromotionStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserPromotionStatusLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserPromotionStatusLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserPromotionStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserPromotionStatusLogic {
	return &GetUserPromotionStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserPromotionStatusLogic) GetUserPromotionStatus(in *promotion.GetUserPromotionStatusRequest) (*promotion.GetUserPromotionStatusResponse, error) {
	res := &promotion.GetUserPromotionStatusResponse{}

	stats, err := checkPromotionsStatus(l, in.PromotionIds, in.UserId)
	if err != nil {
		return res, nil
	}

	res.Items = stats
	return res, nil
}

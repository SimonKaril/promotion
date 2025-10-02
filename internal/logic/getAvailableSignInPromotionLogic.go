package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAvailableSignInPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAvailableSignInPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAvailableSignInPromotionLogic {
	return &GetAvailableSignInPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAvailableSignInPromotionLogic) GetAvailableSignInPromotion(in *promotion.GetAvailableSignInPromotionRequest) (*promotion.GetAvailableSignInPromotionResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetAvailableSignInPromotionResponse{}, nil
}

package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateExternalPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateExternalPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateExternalPromotionLogic {
	return &UpdateExternalPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateExternalPromotionLogic) UpdateExternalPromotion(in *promotion.UpdateExternalPromotionRequest) (*promotion.CreateExternalPromotionResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.CreateExternalPromotionResponse{}, nil
}

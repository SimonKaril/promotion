package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type QuitPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQuitPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuitPromotionLogic {
	return &QuitPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *QuitPromotionLogic) QuitPromotion(in *promotion.QuitPromotionRequest) (*promotion.BaseResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.BaseResponse{}, nil
}

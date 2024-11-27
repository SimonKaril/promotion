package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type JoinPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewJoinPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *JoinPromotionLogic {
	return &JoinPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *JoinPromotionLogic) JoinPromotion(in *promotion.JoinPromotionRequest) (*promotion.BaseResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.BaseResponse{}, nil
}

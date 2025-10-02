package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionRewardListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionRewardListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionRewardListLogic {
	return &GetPromotionRewardListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionRewardListLogic) GetPromotionRewardList(in *promotion.GetPromotionRewardListRequest) (*promotion.GetPromotionRewardListResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetPromotionRewardListResponse{}, nil
}

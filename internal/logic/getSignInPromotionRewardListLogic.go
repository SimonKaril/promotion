package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetSignInPromotionRewardListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetSignInPromotionRewardListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetSignInPromotionRewardListLogic {
	return &GetSignInPromotionRewardListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetSignInPromotionRewardListLogic) GetSignInPromotionRewardList(in *promotion.GetSignInPromotionRewardListRequest) (*promotion.GetSignInPromotionRewardListResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetSignInPromotionRewardListResponse{}, nil
}

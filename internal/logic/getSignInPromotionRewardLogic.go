package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetSignInPromotionRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetSignInPromotionRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetSignInPromotionRewardLogic {
	return &GetSignInPromotionRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetSignInPromotionRewardLogic) GetSignInPromotionReward(in *promotion.GetSignInPromotionRewardRequest) (*promotion.GetSignInPromotionRewardResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetSignInPromotionRewardResponse{}, nil
}

package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserSignInRewardItemLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserSignInRewardItemLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserSignInRewardItemLogic {
	return &GetUserSignInRewardItemLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserSignInRewardItemLogic) GetUserSignInRewardItem(in *promotion.GetUserSignInRewardItemRequest) (*promotion.GetUserSignInRewardItemResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetUserSignInRewardItemResponse{}, nil
}

package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CancelSignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCancelSignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelSignInRewardLogic {
	return &CancelSignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CancelSignInRewardLogic) CancelSignInReward(in *promotion.CancelSignInRewardRequest) (*promotion.BaseResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.BaseResponse{}, nil
}

package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReceiveUserSignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReceiveUserSignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReceiveUserSignInRewardLogic {
	return &ReceiveUserSignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReceiveUserSignInRewardLogic) ReceiveUserSignInReward(in *promotion.ReceiveUserSignInRewardRequest) (*promotion.BaseResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.BaseResponse{}, nil
}

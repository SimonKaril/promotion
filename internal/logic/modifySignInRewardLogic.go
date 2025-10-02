package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ModifySignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewModifySignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ModifySignInRewardLogic {
	return &ModifySignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ModifySignInRewardLogic) ModifySignInReward(in *promotion.ModifySignInRewardRequest) (*promotion.BaseResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.BaseResponse{}, nil
}

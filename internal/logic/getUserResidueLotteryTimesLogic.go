package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserResidueLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserResidueLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserResidueLotteryTimesLogic {
	return &GetUserResidueLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserResidueLotteryTimesLogic) GetUserResidueLotteryTimes(in *promotion.GetUserResidueLotteryTimesRequest) (*promotion.GetUserResidueLotteryTimesResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetUserResidueLotteryTimesResponse{}, nil
}

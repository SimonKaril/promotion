package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ChangeUserLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewChangeUserLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeUserLotteryTimesLogic {
	return &ChangeUserLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ChangeUserLotteryTimesLogic) ChangeUserLotteryTimes(in *promotion.ChangeUserLotteryTimesRequest) (*promotion.ChangeUserLotteryTimesResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.ChangeUserLotteryTimesResponse{}, nil
}

package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserLotteryTimesRecordLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserLotteryTimesRecordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLotteryTimesRecordLogic {
	return &GetUserLotteryTimesRecordLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserLotteryTimesRecordLogic) GetUserLotteryTimesRecord(in *promotion.GetUserLotteryTimesRecordRequest) (*promotion.GetUserLotteryTimesRecordResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetUserLotteryTimesRecordResponse{}, nil
}

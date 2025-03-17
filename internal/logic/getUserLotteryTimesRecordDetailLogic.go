package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserLotteryTimesRecordDetailLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserLotteryTimesRecordDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLotteryTimesRecordDetailLogic {
	return &GetUserLotteryTimesRecordDetailLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserLotteryTimesRecordDetailLogic) GetUserLotteryTimesRecordDetail(in *promotion.GetUserLotteryTimesRecordDetailRequest) (*promotion.GetUserLotteryTimesRecordDetailResponse, error) {
	// todo: add your logic here and delete this line

	return &promotion.GetUserLotteryTimesRecordDetailResponse{}, nil
}

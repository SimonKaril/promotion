package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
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
	loc, err := time.LoadLocation(in.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.UnixMilli(in.Timestamp).In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
	list, total, err := l.svcCtx.Dao.UserSpinTimesDetailRecordDao().List(l.ctx, model.UserSpinTimesDetailRecord{UserId: in.UserId, Currency: in.Currency}, db.DescOrder("create_time"), db.PaginationScope(pageTo(in.Pagination)), db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Errorf("list user spin time record err: %v", err)
		return &promotion.GetUserLotteryTimesRecordDetailResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	in.Pagination.Total = total
	return &promotion.GetUserLotteryTimesRecordDetailResponse{BaseResp: successResp(), Pagination: in.Pagination, Records: dto.UserSpinTimesDetailRecordsDto(list)}, nil
}

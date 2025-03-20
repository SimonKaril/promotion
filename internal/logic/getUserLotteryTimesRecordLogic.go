package logic

import (
	"context"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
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
	list, total, err := l.svcCtx.Dao.UserSpinTimesRecordDao().List(l.ctx, model.UserSpinTimesRecord{UserId: in.UserId, Currency: in.Currency}, db.DescOrder("create_time"), db.PaginationScope(pageTo(in.Pagination)))
	if err != nil {
		l.Errorf("list user spin time record err: %v", err)
		return &promotion.GetUserLotteryTimesRecordResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	in.Pagination.Total = total
	return &promotion.GetUserLotteryTimesRecordResponse{BaseResp: successResp(), Pagination: in.Pagination, Records: dto.UserSpinTimesRecordsDto(list)}, nil
}

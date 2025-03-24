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
	res := &promotion.GetUserLotteryTimesRecordResponse{}

	records, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListByModel(l.ctx, &model.UserSpinTimesRecord{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	},
		db.PaginationScope(pageTo(in.Pagination)),
		db.DescOrder("id desc"))
	if err != nil {
		l.Errorf("UserSpinTimesRecordDao.PageListByModel err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Records = make([]*promotion.UserLotteryTimesRecord, 0, len(records))
	res.UserId = in.UserId
	for _, record := range records {
		record := record
		res.Records = append(res.Records, dto.UserSpinTimesRecordDto(&record))
	}

	count, err := l.svcCtx.Dao.UserSpinTimesRecordDao().CountByModel(l.ctx, &model.UserSpinTimesRecord{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil {
		l.Errorf("UserSpinTimesRecordDao.CountByModel err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	in.Pagination.Total = count
	res.Pagination = in.Pagination

	return res, nil
}

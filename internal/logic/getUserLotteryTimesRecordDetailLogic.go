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
	res := &promotion.GetUserLotteryTimesRecordDetailResponse{}
	records, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().PageListByModel(l.ctx, &model.UserSpinTimesRecordDetail{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	},
		db.PaginationScope(pageTo(in.Pagination)),
		db.DescOrder("id desc"))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Records = make([]*promotion.UserLotteryTimesRecordDetail, 0, len(records))
	res.UserId = in.UserId
	for _, record := range records {
		record := record
		res.Records = append(res.Records, dto.UserSpinTimesRecordDetailDto(&record))
	}

	count, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().CountByModel(l.ctx, &model.UserSpinTimesRecordDetail{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil {
		l.Errorf("UserSpinTimesRecordDetailDao.CountByModel err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	in.Pagination.Total = count
	res.Pagination = in.Pagination

	return res, nil
}

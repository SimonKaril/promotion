package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserLotteryTimesRecordLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserLotteryTimesRecordLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserLotteryTimesRecordLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserLotteryTimesRecordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLotteryTimesRecordLogic {
	return &GetUserLotteryTimesRecordLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserLotteryTimesRecordLogic) GetUserLotteryTimesRecord(in *promotion.GetUserLotteryTimesRecordRequest) (*promotion.GetUserLotteryTimesRecordResponse, error) {
	in.Pagination = paginationCheck(in.Pagination)
	res := &promotion.GetUserLotteryTimesRecordResponse{BaseResp: successResp()}
	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorNoAvailablePromotion, svcErr.ErrorNoAvailablePromotionTxt)
		return res, nil
	}

	total, records, err := l.svcCtx.Dao.UserSpinTimesRecordDao().PageListByModel(l.ctx, &model.UserSpinTimesRecord{
		UserId:      in.UserId,
		PromotionId: prom.PromotionId,
		Currency:    in.Currency,
	},
		db.PaginationScope(pageTo(in.Pagination)),
		db.DescOrder("id"))
	if err != nil {
		l.Errorf("UserSpinTimesRecordDao.PageListByModel err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Records = make([]*promotion.UserLotteryTimesRecord, 0, len(records))
	res.UserId = in.UserId
	for _, record := range records {
		record := record
		res.Records = append(res.Records, dto.UserSpinTimesRecordDto(record))
	}

	in.Pagination.Total = total
	res.Pagination = in.Pagination

	return res, nil
}

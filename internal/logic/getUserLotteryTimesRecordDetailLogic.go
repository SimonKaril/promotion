package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/utils"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserLotteryTimesRecordDetailLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserLotteryTimesRecordDetailLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserLotteryTimesRecordDetailLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserLotteryTimesRecordDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLotteryTimesRecordDetailLogic {
	return &GetUserLotteryTimesRecordDetailLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserLotteryTimesRecordDetailLogic) GetUserLotteryTimesRecordDetail(in *promotion.GetUserLotteryTimesRecordDetailRequest) (*promotion.GetUserLotteryTimesRecordDetailResponse, error) {
	in.Pagination = paginationCheck(in.Pagination)
	res := &promotion.GetUserLotteryTimesRecordDetailResponse{BaseResp: successResp()}

	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorNoAvailablePromotion, svcErr.ErrorNoAvailablePromotionTxt)
		return res, nil
	}

	record, err := l.svcCtx.Dao.UserSpinTimesRecordDao().GetByModel(l.ctx, &model.UserSpinTimesRecord{Id: in.RecordId})
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	start, end := utils.GetTodayStartEndFromTimestamp(record.CreateTime, in.Timezone)

	total, records, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().PageListByModel(l.ctx, &model.UserSpinTimesRecordDetail{
		UserId:      in.UserId,
		PromotionId: prom.PromotionId,
		Currency:    in.Currency,
	},
		db.PaginationScope(pageTo(in.Pagination)),
		db.DescOrder("id"),
		db.Where("operation_type <= ?", promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
		db.CreateTimeBetweenScope(start, end))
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

	in.Pagination.Total = total
	res.Pagination = in.Pagination

	return res, nil
}

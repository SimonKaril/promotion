package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserResidueLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserResidueLotteryTimesLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserResidueLotteryTimesLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserResidueLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserResidueLotteryTimesLogic {
	return &GetUserResidueLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserResidueLotteryTimesLogic) GetUserResidueLotteryTimes(in *promotion.GetUserResidueLotteryTimesRequest) (*promotion.GetUserResidueLotteryTimesResponse, error) {
	res := &promotion.GetUserResidueLotteryTimesResponse{BaseResp: successResp()}
	prom, err := GetCompanyLatestLuckyWheelPromotion(l.ctx, l, in.CompanyId)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}

	res.CurrencyCode = prom.Promotion.CurrencyCode
	if prom.Promotion.EventEnd < time.Now().UnixMilli() {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}

	records, err := l.svcCtx.Dao.UserSpinTimesRecordDao().GetNearestRecordByUserIds(l.ctx, in.UserIds, prom.PromotionId)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	recordsMap := make(map[int64][]*model.UserSpinTimesRecord)
	for _, record := range records {
		record := record
		recordsMap[record.UserId] = append(recordsMap[record.UserId], record)
	}
	res.ResidueTimesInfo = make([]*promotion.UserResidueLotteryTimes, 0, len(in.UserIds))
	for _, userId := range in.UserIds {
		data := make([]*promotion.LotteryTimes, 0, len(recordsMap[userId]))
		for _, record := range recordsMap[userId] {
			data = append(data, &promotion.LotteryTimes{
				Currency:     record.Currency,
				ResidueTimes: record.ResidueTimes,
				UsedTimes:    record.UsedTimes,
			})
		}
		res.ResidueTimesInfo = append(res.ResidueTimesInfo, &promotion.UserResidueLotteryTimes{
			UserId: userId,
			Data:   data,
		})
	}
	return res, nil
}

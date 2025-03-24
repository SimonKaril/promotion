package logic

import (
	"context"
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

func NewGetUserResidueLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserResidueLotteryTimesLogic {
	return &GetUserResidueLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserResidueLotteryTimesLogic) GetUserResidueLotteryTimes(in *promotion.GetUserResidueLotteryTimesRequest) (*promotion.GetUserResidueLotteryTimesResponse, error) {
	res := &promotion.GetUserResidueLotteryTimesResponse{BaseResp: successResp()}
	records, err := l.svcCtx.Dao.UserSpinTimesRecordDao().GetNearestRecordByUserIds(l.ctx, in.UserIds, in.PromotionId)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	recordsMap := make(map[int64][]*model.UserSpinTimesRecord)
	for _, record := range records {
		record := record
		if _, ok := recordsMap[record.UserId]; !ok {
			recordsMap[record.UserId] = make([]*model.UserSpinTimesRecord, 0)
		}
		recordsMap[record.UserId] = append(recordsMap[record.UserId], &record)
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

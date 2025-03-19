package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
)

type ChangeUserLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewChangeUserLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeUserLotteryTimesLogic {
	return &ChangeUserLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ChangeUserLotteryTimesLogic) ChangeUserLotteryTimes(in *promotion.ChangeUserLotteryTimesRequest) (*promotion.ChangeUserLotteryTimesResponse, error) {
	res := &promotion.ChangeUserLotteryTimesResponse{BaseResp: successResp()}
	record, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(l.ctx, nil, in.UserId, in.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	switch in.Operation {
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationManual:
		record.ManualGiftTimes += in.Times
		record.ResidueTimes += in.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem:
		record.SystemGiftTimes += in.Times
		record.ResidueTimes += in.Times
	}

	err = l.svcCtx.Dao.UserSpinTimesRecordDao().Save(l.ctx, record)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	detailRecord := model.UserSpinTimesDetailRecord{
		UserId:        in.UserId,
		PromotionId:   in.PromotionId,
		Currency:      in.Currency,
		Times:         in.Times,
		OperationType: int32(in.Operation),
		Extra:         datatypes.NewJSONType(model.UserSpinTimesDetailRecordExtra{Remark: in.Remark}),
	}
	err = l.svcCtx.Dao.UserSpinTimesDetailRecordDao().Save(l.ctx, &detailRecord)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Times = record.ResidueTimes
	res.UserId = in.UserId
	return res, nil
}

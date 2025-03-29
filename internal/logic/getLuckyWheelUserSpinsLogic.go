package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type GetLuckyWheelUserSpinsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetLuckyWheelUserSpinsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLuckyWheelUserSpinsLogic {
	return &GetLuckyWheelUserSpinsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetLuckyWheelUserSpinsLogic) GetLuckyWheelUserSpins(in *promotion.GetLuckyWheelUserSpinsRequest) (*promotion.GetLuckyWheelUserSpinsResponse, error) {
	res := &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: successResp()}
	if in.UserId <= 0 || in.PromotionId <= 0 {
		return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	// 获取用户抽奖次数
	record, err := l.svcCtx.Dao.UserSpinTimesRecordDao().GetByModel(l.ctx, &model.UserSpinTimesRecord{
		UserId:      in.UserId,
		PromotionId: in.PromotionId,
		Currency:    in.Currency,
	}, db.DescOrder("id"))
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		} else {
			return res, nil
		}
	}

	start, end := instrument.GetStartAndEndOfTodayByTimezone(in.Timezone)
	where := model.UserSpinTimesRecordDetail{
		UserId:        in.UserId,
		PromotionId:   in.PromotionId,
		Currency:      in.Currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
	}
	todaySpins, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().Count(l.ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Errorf("get user spins today failed, err: %v", err)
		return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	res.TotalSpins = record.ResidueTimes
	res.TodaySpins = int32(todaySpins)
	return res, nil
}

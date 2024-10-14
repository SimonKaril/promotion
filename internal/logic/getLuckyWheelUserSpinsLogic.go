package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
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
	if in.UserId <= 0 || in.PromotionId <= 0 {
		return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	// 1. 获取用户抽奖次数
	totalSpins, err := l.svcCtx.Dao.UserSpinsDao().Count(l.ctx, db.UserIdScope(in.UserId), db.PromotionIdScope(in.PromotionId))
	if err != nil {
		return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	start, end := GetStartAndEndOfTodayByTimezone(in.Timezone)
	todaySpins, err := l.svcCtx.Dao.UserSpinsDao().Count(l.ctx, db.UserIdScope(in.UserId), db.PromotionIdScope(in.PromotionId), db.CreateTimeBetweenScope(start, end))
	if err != nil {
		return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	return &promotion.GetLuckyWheelUserSpinsResponse{BaseResp: successResp(), TotalSpins: int32(totalSpins), TodaySpins: int32(todaySpins)}, nil
}

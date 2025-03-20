package logic

import (
	"context"
	"fmt"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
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
	start, end := GetStartAndEndOfTodayByTimezone(in.Timezone)
	list, _, err := l.svcCtx.Dao.UserSpinTimesRecordDao().List(l.ctx, model.UserSpinTimesRecord{}, db.UserIdsInScope(in.UserIds), db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Errorf("list user spin time record err: %v", err)
		return &promotion.GetUserResidueLotteryTimesResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	resp := make(map[int64]*promotion.UserResidueTimes)
	for _, v := range list {
		if resp[v.UserId] == nil {
			userResidueTimes := make(map[string]string)
			userResidueTimes[v.Currency] = fmt.Sprintf("%d/%d", v.UsedTimes, v.UsedTimes+v.ResidueTimes)
			resp[v.UserId] = &promotion.UserResidueTimes{UserResidueTimes: userResidueTimes}
		}
		resp[v.UserId].UserResidueTimes[v.Currency] = fmt.Sprintf("%d/%d", v.UsedTimes, v.UsedTimes+v.ResidueTimes)
	}
	return &promotion.GetUserResidueLotteryTimesResponse{}, nil
}

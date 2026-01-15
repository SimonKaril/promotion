package logic

import (
	"context"

	activity "git.168tzi.com/cash/common/protocol/bonus"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetActivityBaseInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetActivityBaseInfoLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetActivityBaseInfoLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetActivityBaseInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetActivityBaseInfoLogic {
	return &GetActivityBaseInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetActivityBaseInfo 新加的接口，统一活动管理中的活动和运营管理中的活动
func (l *GetActivityBaseInfoLogic) GetActivityBaseInfo(in *promotion.GetActivityBaseInfoRequest) (*promotion.GetActivityBaseInfoResponse, error) {
	res := &promotion.GetActivityBaseInfoResponse{BaseResp: successResp()}
	activities := make([]*promotion.ActivityBaseInfo, 0)

	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.PromotionCompanyScope(in.CompanyId),
		db.PromotionIdsScope(in.PromotionIds), db.UnScoped())
	if err != nil {
		l.Errorf("GetCompanyActivityBaseInfo error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	activities = append(activities, PromotionListToActivityList(promotions, in.Language)...)
	res.BaseInfo = activities

	promotionIds := make([]int64, 0, len(promotions))
	for _, prom := range promotions {
		promotionIds = append(promotionIds, prom.Id)
	}

	activityIds := utils.Difference(in.PromotionIds, promotionIds)
	if len(activityIds) > 0 {
		allActivity, err := activity.NewActivityClient(l.svcCtx.ActivityCli.Conn()).ListBaseInfoByIds(l.ctx,
			&activity.ListByIdsRequest{CompanyId: in.CompanyId, Ids: activityIds})
		if err != nil {
			l.Errorf("GetCompanyActivityBaseInfo error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}
		if allActivity.BaseResp != nil && allActivity.BaseResp.Code != svcErr.Success {
			res.BaseResp = packageBaseResponse(allActivity.BaseResp.Code, allActivity.BaseResp.Message)
			return res, nil
		}

		tempActivities, resp := GetActivityDetailInfo(l, allActivity.Items, in.CompanyId, in.Language)
		if resp != nil {
			res.BaseResp = resp
			return res, nil
		}

		activities = append(activities, tempActivities...)
	}

	res.BaseInfo = activities

	return res, nil
}

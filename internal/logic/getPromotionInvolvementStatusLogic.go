package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/promEnum"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionInvolvementStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetPromotionInvolvementStatusLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetPromotionInvolvementStatusLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetPromotionInvolvementStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionInvolvementStatusLogic {
	return &GetPromotionInvolvementStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionInvolvementStatusLogic) GetPromotionInvolvementStatus(in *promotion.GetPromotionInvolvementStatusRequest) (*promotion.GetPromotionInvolvementStatusResponse, error) {
	res := &promotion.GetPromotionInvolvementStatusResponse{}
	//找到用户参与的活动
	involvementStat, err := l.svcCtx.Dao.UserInvolvementStatDao().GetUserInvolvement(l.ctx, in.UserId, db.PromotionFilterScope(
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
	), db.DescOrder("create_time"))

	if err != nil {
		l.Errorf("GetPromotionInvolvementStatus GetPromotionInvolvementStatus failed: %+v, userId: %d", err, in.UserId)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if involvementStat != nil {
		res.PromotionId = involvementStat.PromotionId
		res.PromotionTitle = involvementStat.Promotion.Title
		// 获取活动的完成情况, 注册送和邀请送都强制默认参与，只有充值送、首充送和转盘送可以主动参与和退出，在没有享受优惠和没法完成的情况下可以主动退出（也可以直接通过主动参与退出这些活动）
		status, err := checkPromotionStatus(l, &involvementStat.Promotion, in.UserId)
		if err != nil {
			l.Errorf("GetPromotionInvolvementStatus checkPromotionStatus failed: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}

		if status > promEnum.PromotionStat_Compeleted {
			res.CanExit = true
		}
	}

	return res, nil
}

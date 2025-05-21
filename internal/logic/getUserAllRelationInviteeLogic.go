package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserAllRelationInviteeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserAllRelationInviteeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserAllRelationInviteeLogic {
	return &GetUserAllRelationInviteeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserAllRelationInviteeLogic) GetUserAllRelationInvitee(in *promotion.GetUserAllRelationInviteeRequest) (*promotion.GetUserAllRelationInviteeResponse, error) {
	res := &promotion.GetUserAllRelationInviteeResponse{BaseResp: successResp()}
	stats, _, err := l.svcCtx.Dao.UserInvitationStatsDao().List(l.ctx, db.InviteStatInviter(in.InviterId))
	if err != nil {
		logx.WithContext(l.ctx).Errorf("UserInvitationStatsDao List err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.InviteeIds = make([]int64, 0)
	for _, v := range stats {
		res.InviteeIds = append(res.InviteeIds, v.InviteeId)
	}

	return res, nil
}

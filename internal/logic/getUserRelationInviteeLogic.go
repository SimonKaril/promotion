package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserRelationInviteeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserRelationInviteeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserRelationInviteeLogic {
	return &GetUserRelationInviteeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserRelationInviteeLogic) GetUserRelationInvitee(in *promotion.GetUserRelationInviteeRequest) (*promotion.GetUserRelationInviteeResponse, error) {
	res := &promotion.GetUserRelationInviteeResponse{BaseResp: successResp()}

	scopes := make([]db.Scopef, 0)
	scopes = append(scopes, db.InviteStatInviter(in.InviterId))
	if len(in.InviteeIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviteeIds(in.InviteeIds))
	}
	if in.StartTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeAboveScope(in.StartTimeStamp))
	}
	if in.EndTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeBelowScope(in.EndTimeStamp))
	}

	scopes = append(scopes, db.InviteStatDisbursedScope(true))
	scopes = append(scopes, db.DescOrder("invitee_id"))
	scopes = append(scopes, db.PaginationScope(pageTo(in.Pagination)))

	//找到所有符合条件的被邀请人的用户Id
	stats, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, scopes...)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("GetUserRelationInviteeLogic UserInvitationStatsDao.PageList error: %s", err.Error())
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.InviteeIds = make([]int64, 0)
	for i, v := range stats {
		res.InviteeIds = append(res.InviteeIds, v.InviteeId)
		if i == 0 {
			res.AgentId = v.AgentId
			res.InviterId = v.InviterId
		}
	}
	//统计总数据条数
	scopes = scopes[:len(scopes)-1]
	total, err := l.svcCtx.Dao.UserInvitationStatsDao().Count(l.ctx, scopes...)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("GetUserRelationInviteeLogic UserInvitationStatsDao.Count error: %s", err.Error())
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Total = total

	return res, nil
}

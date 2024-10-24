package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserInvitePromotionInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserInvitePromotionInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserInvitePromotionInfoLogic {
	return &GetUserInvitePromotionInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserInvitePromotionInfoLogic) GetUserInvitePromotionInfo(in *promotion.GetInvitePromotionUserInfoRequest) (*promotion.GetInvitePromotionUserInfoResponse, error) {
	res := promotion.GetInvitePromotionUserInfoResponse{}

	if in.Id <= 0 || in.UserId <= 0 {
		logx.Errorf("get invite promotion user info fail: userId: %d, Id: %d%", in.Id, in.UserId)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return &res, nil
	}

	invitePromotion, err := l.svcCtx.Dao.UserInvitePromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		logx.Errorf("get invite promotion user info err: %+v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return &res, err
	}

	inviteStatList, _, err := l.svcCtx.Dao.UserInvitationStatsDao().List(l.ctx,
		db.InviteStatInviter(in.UserId))

	inviteUserInfo := promotion.InvitePromotionUserInfo{Items: make([]*promotion.CashItem, 0)}
	for _, stat := range inviteStatList {
		if stat.Disbursed {
			inviteUserInfo.AchieveUsers++
		}
		inviteUserInfo.RegisterUsers++
	}

	lists, err := l.svcCtx.Dao.PromotionTransactionDao().ListWithScope(l.ctx,
		db.PromotionIdScope(invitePromotion.PromotionId),
		db.UserIdScope(in.UserId))
	if err != nil {
		logx.Errorf("get invite promotion user info err: %+v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return &res, err
	}

	currencyMap := make(map[string]int64)
	for _, item := range lists {
		currencyMap[item.Currency] += item.Amount.IntPart()
	}

	for k, v := range currencyMap {
		inviteUserInfo.Items = append(inviteUserInfo.Items, &promotion.CashItem{Currency: k, Amount: v})
	}

	res.BaseResp = successResp()
	res.InviteUserInfo = &inviteUserInfo
	return &res, nil
}

package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"time"
)

type GetUserInvitePromotionInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserInvitePromotionInfoLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserInvitePromotionInfoLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserInvitePromotionInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserInvitePromotionInfoLogic {
	return &GetUserInvitePromotionInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserInvitePromotionInfoLogic) GetUserInvitePromotionInfo(in *promotion.GetInvitePromotionUserInfoRequest) (*promotion.GetInvitePromotionUserInfoResponse, error) {
	res := &promotion.GetInvitePromotionUserInfoResponse{}

	if in.UserId <= 0 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	userInfo, err := getUserInfoFromUserId(l, in.UserId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserId failed, err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserId(l, userInfo.CompanyId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserId failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	logx.Infof("getUserInfoFromUserId:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency

	//找到用户可能参与过的邀请活动
	total, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx, db.PromotionCompanyScope(userInfo.CompanyId), db.PromotionSourceScope(promEnum.PromotionAwardSourceInviter), db.EventStartTimeBeforeScope(time.Now().UnixMilli()), db.EventEndTimeAfterScope(userInfo.CreateTime))
	if err != nil {
		logx.Errorf("GetUserInvitePromotionInfo PromotionDao List fail: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	inviteUserInfo := promotion.InvitePromotionUserInfo{Items: make([]*promotion.CashItem, 0, len(currencies))}
	if total >= 1 {
		inviteStatList, _, err := l.svcCtx.Dao.UserInvitationStatsDao().List(l.ctx,
			db.InviteStatInviter(in.UserId))
		for _, stat := range inviteStatList {
			if stat.Disbursed {
				inviteUserInfo.AchieveUsers++
			}
			//注册人数移动到 gateway 去统计了
			//inviteUserInfo.RegisterUsers++
		}

		lists, err := l.svcCtx.Dao.PromotionTransactionDao().ListWithScope(l.ctx,
			db.UserIdScope(in.UserId),
			db.PromotionCompanyScope(userInfo.CompanyId),
			db.PromotionSourceScope(promEnum.PromotionAwardSourceInviter))

		if err != nil {
			logx.Errorf("GetUserInvitePromotionInfo PromotionTransactionDao ListWithScope err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}

		currencyMap := make(map[string]int64)
		for _, item := range lists {
			currencyMap[item.Currency] += item.Amount.IntPart()
		}
		for _, currency := range currencies {
			if v, ok := currencyMap[currency]; ok {
				inviteUserInfo.Items = append(inviteUserInfo.Items, &promotion.CashItem{Currency: currency, Amount: v})
				continue
			}

			inviteUserInfo.Items = append(inviteUserInfo.Items, &promotion.CashItem{Currency: currency, Amount: 0})
		}
	} else {
		for _, currency := range currencies {
			inviteUserInfo.Items = append(inviteUserInfo.Items, &promotion.CashItem{Currency: currency, Amount: 0})
		}
	}

	res.BaseResp = successResp()
	res.InviteUserInfo = &inviteUserInfo
	return res, nil
}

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
	res := promotion.GetInvitePromotionUserInfoResponse{}

	if in.UserId <= 0 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return &res, nil
	}

	//找到用户参加过的所有活动
	promIds, err := l.svcCtx.Dao.PromotionTransactionDao().DistinctIntRow(l.ctx, "promotion_id", db.UserIdScope(in.UserId))
	if err != nil {
		logx.Errorf("GetUserInvitePromotionInfo DistinctStringRow fail: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return &res, nil
	}
	//找到所有的 邀请活动
	promotions, total, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.IdsScope(promIds), db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)))
	if err != nil {
		logx.Errorf("GetUserInvitePromotionInfo PromotionDao List fail: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return nil, err
	}

	userInfo, err := getUserInfoFromUserIdNoCache(l, in.UserId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserIdNoCache failed, err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return nil, err
	}
	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserIdNoCache(l, userInfo.CompanyId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserIdNoCache failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return nil, err
	}
	logx.Infof("getUserInfoFromUserIdNoCache:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency

	inviteUserInfo := promotion.InvitePromotionUserInfo{Items: make([]*promotion.CashItem, 0, len(currencies))}
	if total >= 1 {
		promotionIds := make([]int64, 0)
		for _, prom := range promotions {
			promotionIds = append(promotionIds, prom.Id)
		}

		inviteStatList, _, err := l.svcCtx.Dao.UserInvitationStatsDao().List(l.ctx,
			db.InviteStatInviter(in.UserId))
		for _, stat := range inviteStatList {
			if stat.Disbursed {
				inviteUserInfo.AchieveUsers++
			}
			inviteUserInfo.RegisterUsers++
		}

		lists, err := l.svcCtx.Dao.PromotionTransactionDao().ListWithScope(l.ctx,
			db.UserIdScope(in.UserId),
			db.PromotionIdsInScope(promotionIds))
		if err != nil {
			logx.Errorf("GetUserInvitePromotionInfo PromotionTransactionDao ListWithScope err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, err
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
	return &res, nil
}

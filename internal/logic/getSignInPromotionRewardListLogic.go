package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetSignInPromotionRewardListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetSignInPromotionRewardListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetSignInPromotionRewardListLogic {
	return &GetSignInPromotionRewardListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetSignInPromotionRewardListLogic) GetSignInPromotionRewardList(in *promotion.GetSignInPromotionRewardListRequest) (*promotion.GetSignInPromotionRewardListResponse, error) {
	// 查找已存在的reward如果已超出待领取时间，则更新为已失效
	err := l.svcCtx.Dao.SignInRewardDao().UpdateColumn(l.ctx, "award_status", promotion.SignInAwardStatus_SignInAwardStatusExpired, db.Where("expire_time <= ?", time.Now().UnixMilli()), db.Where("expire_time != ?", 0), db.Where("award_status != ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	if err != nil {
		logx.WithContext(l.ctx).Errorf("GetPromotionRewardList SignInRewardDao().UpdateColumn error: %v", err)
	}

	res := &promotion.GetSignInPromotionRewardListResponse{BaseResp: successResp()}
	scopes := []db.Scopef{
		db.Where("user_id = ?", in.UserId),
		db.Where("company_id = ?", in.CompanyId),
		db.Where("`key` = ?", promotion.PromotionType_PromotionTypeSignIn),
	}
	if in.Type == promotion.UserAwardListType_UserAwardListTypeWaitCollect {
		scopes = append(scopes, db.Where("award_status = ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	} else if in.Type == promotion.UserAwardListType_UserAwardListTypeCollected {
		scopes = append(scopes, db.Where("award_status != ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	} else {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	rewards, err := l.svcCtx.Dao.SignInRewardDao().List(l.ctx, scopes...)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Rewards = dto.UserSignInRewardsDto(rewards)

	return res, nil
}

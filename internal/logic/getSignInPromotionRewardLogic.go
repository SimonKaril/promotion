package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetSignInPromotionRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetSignInPromotionRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetSignInPromotionRewardLogic {
	return &GetSignInPromotionRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetSignInPromotionRewardLogic) GetSignInPromotionReward(in *promotion.GetSignInPromotionRewardRequest) (*promotion.GetSignInPromotionRewardResponse, error) {
	// 查找已存在的reward如果已超出待领取时间，则更新为已失效
	err := l.svcCtx.Dao.SignInRewardDao().UpdateColumn(l.ctx, "award_status", promotion.SignInAwardStatus_SignInAwardStatusExpired, db.Where("expire_time <= ?", time.Now().UnixMilli()), db.Where("expire_time != ?", 0), db.Where("award_status != ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	if err != nil {
		logx.WithContext(l.ctx).Errorf("GetPromotionRewardList SignInRewardDao().UpdateColumn error: %v", err)
	}

	res := &promotion.GetSignInPromotionRewardResponse{BaseResp: successResp()}
	rewards, err := l.svcCtx.Dao.SignInRewardDao().List(l.ctx,
		db.Where("user_id = ?", in.UserId),
		db.Where("company_id = ?", in.CompanyId),
		db.Where("`key` = ?", promotion.PromotionType_PromotionTypeSignIn),
		db.Where("award_status = ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect),
	)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.Awards = dto.SignInRewardsDto(rewards)

	return res, nil
}

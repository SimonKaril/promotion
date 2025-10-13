package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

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

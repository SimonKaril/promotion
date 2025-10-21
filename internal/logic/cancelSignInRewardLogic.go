package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CancelSignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCancelSignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelSignInRewardLogic {
	return &CancelSignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CancelSignInRewardLogic) CancelSignInReward(in *promotion.CancelSignInRewardRequest) (*promotion.BaseResponse, error) {
	res := successResp()
	reward, err := l.svcCtx.Dao.SignInRewardDao().Get(l.ctx, in.Id)
	if err != nil {
		l.Errorf("SignInRewardDao().Get error: %s", err.Error())
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}
	if reward.CompanyID != in.CompanyId {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}
	if reward.AwardStatus != int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect) {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}

	reward.UpdaterID = in.UpdaterId
	reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusCancel)

	err = l.svcCtx.Dao.SignInRewardDao().Save(l.ctx, reward)
	if err != nil {
		l.Errorf("SignInRewardDao().Save error: %s", err.Error())
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	return res, nil
}

package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ModifySignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewModifySignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ModifySignInRewardLogic {
	return &ModifySignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ModifySignInRewardLogic) ModifySignInReward(in *promotion.ModifySignInRewardRequest) (*promotion.BaseResponse, error) {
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
	reward.Remark = in.Remark
	extra := reward.Extra.Data()
	if extra.ConditionCurrency.Id != 0 {
		extra.ConditionCurrency.PromotionStable, _ = decimal.NewFromString(in.Award.Amount)
		curCondExtra := extra.ConditionCurrency.Extra.Data()
		curCondExtra.PromotionRequireAmountFlowMultiplier = in.Award.AwardAmountFlowMultiplier
		extra.ConditionCurrency.Extra = datatypes.NewJSONType(curCondExtra)
	}
	reward.Extra = datatypes.NewJSONType(extra)

	err = l.svcCtx.Dao.SignInRewardDao().Save(l.ctx, reward)
	if err != nil {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}

	return res, nil
}

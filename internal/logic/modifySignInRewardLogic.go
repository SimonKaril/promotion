package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"github.com/jinzhu/copier"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"time"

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

	if reward.CompanyID != in.CompanyId || reward.AwardStatus != int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect) {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}
	var origin model.UserSignInReward
	_ = copier.Copy(&origin, reward)
	reward.UpdaterID = in.UpdaterId
	reward.Remark = in.Remark
	reward.ProcessTime = time.Now().UnixMilli()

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
		l.Errorf("SignInRewardDao().Save(%+v) error: %s", reward, err.Error())
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}
	originExtra := origin.Extra.Data()
	originConditionExtra := originExtra.ConditionCurrency.Extra.Data()
	conditionExtra := extra.ConditionCurrency.Extra.Data()

	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        map[string]interface{}{"单号": reward.TransactionID, "奖励奖金": originExtra.ConditionCurrency.PromotionStable.String(), "流水倍数": originConditionExtra.PromotionRequireAmountFlowMultiplier, "备注": origin.Remark},
		Updated:       map[string]interface{}{"单号": reward.TransactionID, "奖励奖金": extra.ConditionCurrency.PromotionStable.String(), "流水倍数": conditionExtra.PromotionRequireAmountFlowMultiplier, "备注": reward.Remark},
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PAYMENT,
		SecondModule:  "领取奖金记录",
		ActionContent: "修改领取奖金记录",
		RpcApi:        "promotion.ModifySignInReward",
		TargetUserId:  reward.UserID,
		PassFetch:     true,
	})

	return res, nil
}

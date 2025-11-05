package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"github.com/jinzhu/copier"
	"time"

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
	if reward.CompanyID != in.CompanyId || reward.AwardStatus != int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect) {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}
	var origin model.UserSignInReward
	_ = copier.Copy(&origin, reward)
	reward.UpdaterID = in.UpdaterId
	reward.AwardStatus = int8(promotion.SignInAwardStatus_SignInAwardStatusCancel)
	reward.ProcessTime = time.Now().UnixMilli()

	err = l.svcCtx.Dao.SignInRewardDao().Save(l.ctx, reward)
	if err != nil {
		l.Errorf("SignInRewardDao().Save error: %s", err.Error())
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	extra := reward.Extra.Data()
	conditionExtra := extra.ConditionCurrency.Extra.Data()

	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        map[string]interface{}{"单号": reward.TransactionID, "奖励奖金": extra.ConditionCurrency.PromotionStable.String(), "流水倍数": conditionExtra.PromotionRequireAmountFlowMultiplier, "备注": origin.Remark, "状态": getRewardStatus(origin.AwardStatus)},
		Updated:       map[string]interface{}{"单号": reward.TransactionID, "奖励奖金": extra.ConditionCurrency.PromotionStable.String(), "流水倍数": conditionExtra.PromotionRequireAmountFlowMultiplier, "备注": reward.Remark, "状态": getRewardStatus(reward.AwardStatus)},
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PAYMENT,
		SecondModule:  "领取奖金记录",
		ActionContent: "取消领取奖金记录",
		RpcApi:        "promotion.CancelSignInReward",
		TargetUserId:  reward.UserID,
		PassFetch:     true,
	})

	return res, nil
}

func getRewardStatus(s int8) string {
	status := promotion.SignInAwardStatus(s)
	switch status {
	case promotion.SignInAwardStatus_SignInAwardStatusWaitCollect:
		return "等待领取"
	case promotion.SignInAwardStatus_SignInAwardStatusCancel:
		return "已取消"
	case promotion.SignInAwardStatus_SignInAwardStatusCollected:
		return "已领取"
	case promotion.SignInAwardStatus_SignInAwardStatusExpired:
		return "已过期"
	default:
		return "未知"
	}
}

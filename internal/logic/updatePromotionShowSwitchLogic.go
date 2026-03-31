package logic

import (
	"context"
	"encoding/json"
	"errors"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/gorm"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdatePromotionShowSwitchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdatePromotionShowSwitchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePromotionShowSwitchLogic {
	return &UpdatePromotionShowSwitchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdatePromotionShowSwitchLogic) UpdatePromotionShowSwitch(in *promotion.UpdatePromotionShowSwitchReqeust) (*promotion.BaseResponse, error) {
	if err := l.validatePromotionRequest(in); err != nil {
		l.Errorf("validatePromotionRequest error: %v", err)
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
	}

	promo, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, in.PromotionId)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		l.Errorf("GetPromotion error: %v", err)
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt), nil
	}

	if promo == nil {
		l.Errorf("Promotion not found: %v", in.PromotionId)
		return packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt), nil
	}

	if promo.ShowSwitch == in.ShowSwitch {
		return successResp(), nil
	}
	origin := *promo

	promo.ShowSwitch = in.ShowSwitch
	if err := l.svcCtx.Dao.PromotionDao().Save(l.ctx, promo); err != nil {
		l.Errorf("SavePromotion error: %v", err)
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt), nil
	}

	go l.RecordOperationLog(&origin, promo, promo.CompanyId)

	return successResp(), nil
}

func (l *UpdatePromotionShowSwitchLogic) validatePromotionRequest(in *promotion.UpdatePromotionShowSwitchReqeust) error {
	if in == nil {
		return errors.New("request is nil")
	}
	if in.PromotionId <= 0 {
		return errors.New("promotion id is invalid")
	}

	return nil
}

func (l *UpdatePromotionShowSwitchLogic) RecordOperationLog(origin, updated *model.Promotion, targetUserId int64) error {
	originJson, _ := json.Marshal(origin)
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(origin, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_UPDATE),
		ActionContent:   "更新活动/会员网显示",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdatePromotionShowSwitch",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

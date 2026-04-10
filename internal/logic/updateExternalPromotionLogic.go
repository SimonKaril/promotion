package logic

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/datatypes"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateExternalPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateExternalPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateExternalPromotionLogic {
	return &UpdateExternalPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateExternalPromotionLogic) validatePromotionRequest(in *promotion.UpdateExternalPromotionRequest, prom *model.ExternalPromotion) *promotion.BaseResponse {
	if prom.Promotion.Key != int32(promotion.PromotionType_PromotionTypeExternal) {
		return packageBaseResponse(svcErr.SvcErrorPromotionKeyIsWrong, svcErr.ErrorPromotionKeyIsWrong)
	}
	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &prom.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime

	return nil
}

func (l *UpdateExternalPromotionLogic) UpdateExternalPromotion(in *promotion.UpdateExternalPromotionRequest) (*promotion.CreateExternalPromotionResponse, error) {
	res := &promotion.CreateExternalPromotionResponse{BaseResp: successResp()}
	externalPromotion, err := l.svcCtx.Dao.ExternalPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if resp := l.validatePromotionRequest(in, externalPromotion); resp != nil {
		res.BaseResp = resp
		return res, nil
	}
	original := *externalPromotion

	prom := model.Promotion{
		Key:          int32(promotion.PromotionType_PromotionTypeExternal),
		CompanyId:    in.Promotion.CompanyId,
		EventStart:   in.Promotion.EventStart,
		EventEnd:     in.Promotion.EventEnd,
		TypeList:     datatypes.NewJSONSlice(in.Promotion.TypeList),
		BankTypeList: in.Promotion.BankTypeList,
		Extra:        datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
		Id:           externalPromotion.PromotionId,
		Sort:         in.Promotion.Sort,
		MemberType:   instrument.TransformMemberTypeToSingle(in.Promotion.MemberTypes),
		ShowSwitch:   in.Promotion.ShowSwitch,
	}

	externalPromotion.Promotion = prom
	externalPromotion.PromotionId = prom.Id
	externalPromotion.UpdaterId = in.UserId
	externalPromotion.Extra = datatypes.NewJSONType(model.ExternalPromotionExtra{
		RedirectUrlA: in.RedirectUrlA,
		RedirectUrlB: in.RedirectUrlB,
		UniqueCode:   in.UniqueCode,
	})

	externalPromotion, err = l.svcCtx.Dao.ExternalPromotionDao().Save(l.ctx, externalPromotion)
	if err != nil {
		l.Errorf("ExternalPromotionDao.Save error:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(&original, externalPromotion, in.Promotion.CompanyId)
	res.ExternalPromotion = dto.ExternalPromotionDto(externalPromotion)
	return res, nil
}

func (l *UpdateExternalPromotionLogic) RecordOperationLog(original, updated *model.ExternalPromotion, targetUserId int64) error {
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "活动设置",
		ActionType:        int32(opsLog.ActionType_ADD),
		ActionContent:     "更新活动/活动内容",
		OriginJson:        ori,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.UpdateExternalPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

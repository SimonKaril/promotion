package logic

import (
	"context"
	"encoding/json"
	"time"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"gorm.io/datatypes"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateExternalPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateExternalPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateExternalPromotionLogic {
	return &CreateExternalPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateExternalPromotionLogic) validatePromotionRequest(in *promotion.CreateExternalPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)
	}

	return nil
}

func (l *CreateExternalPromotionLogic) CreateExternalPromotion(in *promotion.CreateExternalPromotionRequest) (*promotion.CreateExternalPromotionResponse, error) {
	res := &promotion.CreateExternalPromotionResponse{BaseResp: successResp()}
	if resp := l.validatePromotionRequest(in); resp != nil {
		res.BaseResp = resp
		return res, nil
	}

	prom := model.Promotion{
		Key:          int32(promotion.PromotionType_PromotionTypeExternal),
		CompanyId:    in.Promotion.CompanyId,
		EventStart:   in.Promotion.EventStart,
		EventEnd:     in.Promotion.EventEnd,
		TypeList:     datatypes.NewJSONSlice(in.Promotion.TypeList),
		Extra:        datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
		Sort:         in.Promotion.Sort,
		BankTypeList: in.Promotion.BankTypeList,
		MemberType:   instrument.TransformMemberTypeToSingle(in.Promotion.MemberTypes),
		ShowSwitch:   in.Promotion.ShowSwitch,
	}

	externalPromotion := &model.ExternalPromotion{
		Promotion: prom,
		UpdaterId: in.UserId,
		CreatorId: in.UserId,
		Extra: datatypes.NewJSONType(model.ExternalPromotionExtra{
			RedirectUrlA: in.RedirectUrlA,
			RedirectUrlB: in.RedirectUrlB,
			UniqueCode:   in.UniqueCode,
		}),
	}

	externalPromotion, err := l.svcCtx.Dao.ExternalPromotionDao().Save(l.ctx, externalPromotion)
	if err != nil {
		l.Errorf("ExternalPromotionDao.Save error:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(externalPromotion, in.Promotion.CompanyId)
	res.ExternalPromotion = dto.ExternalPromotionDto(externalPromotion)
	return res, nil
}

func (l *CreateExternalPromotionLogic) RecordOperationLog(updated *model.ExternalPromotion, targetUserId int64) error {
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	_, udt, _ := instrument.FetchModelDiff(nil, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "活动设置",
		ActionType:        int32(opsLog.ActionType_ADD),
		ActionContent:     "新增活动/活动内容",
		OriginJson:        nil,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.CreateExternalPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

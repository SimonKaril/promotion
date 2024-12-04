package logic

import (
	"context"
	"encoding/json"
	"time"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"github.com/shopspring/decimal"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateRegisterPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateRegisterPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateRegisterPromotionLogic {
	return &CreateRegisterPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateRegisterPromotionLogic) validatePromotionRequest(in *promotion.CreateRegisterPromotionRequest) *promotion.BaseResponse {
	//注册送和邀请送都必须是默认参与
	if in.Promotion.JoinType != promotion.PromotionJoinType_PromotionJoinTypeDefault {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if len(in.Promotion.CurrencyCode) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	if resp := l.validatePromotionConditions(in.RegisterPromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	if checkPromotionIsLegal(in.RegisterPromotionConditionList[0], in.Promotion, promotion.PromotionType_PromotionTypeRegister) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeRegister)),
		db.PromotionCompanyScope(in.Promotion.CompanyId))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	if count > 0 {
		return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	}

	count, err = l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionTitleScope(in.Promotion.Title),
		db.PromotionCompanyScope(in.Promotion.CompanyId))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	if count > 0 {
		return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	}
	return nil
}

func (l *CreateRegisterPromotionLogic) validatePromotionConditions(in []*promotion.RegisterPromotionConditionCreate, currencies []string) *promotion.BaseResponse {
	for _, condition := range in {
		if condition.MemberCreateEnd <= condition.MemberCreateStart {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}

		currencyInfoMap := make(map[string]*promotion.RegisterPromotionConditionCurrencyCreate)
		for _, info := range condition.RegisterPromotionConditionCurrencyList {
			// 禁止同一种货币重复配置
			if _, ok := currencyInfoMap[info.Currency]; ok {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			}
			currencyInfoMap[info.Currency] = info
		}
		// 判断货币信息是否完整
		if len(currencyInfoMap) != len(currencies) {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
	}

	return nil
}

func (l *CreateRegisterPromotionLogic) CreateRegisterPromotion(in *promotion.CreateRegisterPromotionRequest) (*promotion.CreateRegisterPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateRegisterPromotionResponse{BaseResp: resp}, nil
	}
	prom := model.Promotion{
		Key:               int32(promotion.PromotionType_PromotionTypeRegister),
		CompanyId:         in.Promotion.CompanyId,
		EventStart:        in.Promotion.EventStart,
		EventEnd:          in.Promotion.EventEnd,
		MemberCreateStart: in.Promotion.MemberCreateStart,
		MemberCreateEnd:   in.Promotion.MemberCreateEnd,
		CurrencyCode:      in.Promotion.CurrencyCode,
		TypeList:          in.Promotion.TypeList,
		Sort:              in.Promotion.Sort,
		ImageLink:         in.Promotion.ImageLink,
		Description:       in.Promotion.Description,
		Title:             in.Promotion.Title,
		GameTypeList:      make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Mode:              in.Promotion.Mode,
		JoinType:          in.Promotion.JoinType,
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Type:    v.Type,
			SubType: v.SubType,
		})
	}

	conditionList := make([]model.RegisterPromotionCondition, 0, len(in.RegisterPromotionConditionList))
	for _, condition := range in.RegisterPromotionConditionList {
		conditionCurrencyList := make([]model.RegisterConditionCurrency, 0, len(condition.RegisterPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.RegisterPromotionConditionCurrencyList {
			conditionCurrencyList = append(conditionCurrencyList, model.RegisterConditionCurrency{
				Currency:        currencyInfo.Currency,
				PromotionStable: decimal.NewFromInt(currencyInfo.PromotionStable),
			})
		}
		conditionList = append(conditionList, model.RegisterPromotionCondition{
			MemberCreateStart:                    condition.MemberCreateStart,
			MemberCreateEnd:                      condition.MemberCreateEnd,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               conditionCurrencyList,
			AutoTimeStamp:                        model.AutoTimeStamp{},
		})
	}

	m := &model.RegisterPromotion{
		Promotion:                      prom,
		RegisterPromotionConditionList: conditionList,
		CreatorId:                      in.CreatorId,
	}

	err := l.svcCtx.Dao.RegisterPromotionDao().Create(l.ctx, m)
	if err != nil {
		logx.Errorf("create register promotion err: %+v", err)
		return &promotion.CreateRegisterPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(m, in.CreatorId)

	return &promotion.CreateRegisterPromotionResponse{BaseResp: successResp(), RegisterPromotion: dto.RegisterPromotionDto(m)}, nil
}

func (l *CreateRegisterPromotionLogic) RecordOperationLog(updated *model.RegisterPromotion, targetUserId int64) error {
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	_, udt, _ := fetchModelDiff(nil, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_ADD),
		ActionContent:   "新增活动/注册送",
		OriginJson:      nil,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.CreateRegisterPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

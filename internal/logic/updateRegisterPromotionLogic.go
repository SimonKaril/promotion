package logic

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateRegisterPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateRegisterPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateRegisterPromotionLogic {
	return &UpdateRegisterPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateRegisterPromotionLogic) UpdateRegisterPromotion(in *promotion.UpdateRegisterPromotionRequest) (*promotion.UpdateRegisterPromotionResponse, error) {
	if in.Id <= 0 {
		return &promotion.UpdateRegisterPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	if in.Promotion.Join != promotion.PromotionJoinType_PromotionJoinTypeDefault {
		logx.Errorf("register promotion must be default involvement. update(%+v)", in)
		return &promotion.UpdateRegisterPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	registerPromo, err := l.svcCtx.Dao.RegisterPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		return &promotion.UpdateRegisterPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if resp := l.validatePromotionRequest(in, registerPromo); resp != nil {
		return &promotion.UpdateRegisterPromotionResponse{BaseResp: resp}, nil
	}

	upsertConditions, deleteConditions, deleteCondCurrencies := l.getConditionUpdateDetails(in.RegisterPromotionConditionList, registerPromo)
	upsertGameTypes, deleteGameTypes := l.getGameTypeUpdateDetails(in, registerPromo)

	jsonData, _ := json.Marshal(in.Promotion.DailyPromotionLimit)
	promo := model.Promotion{
		Id:                  registerPromo.Promotion.Id,
		CompanyId:           in.Promotion.CompanyId,
		Key:                 int32(promotion.PromotionType_PromotionTypeRegister),
		EventStart:          in.Promotion.EventStart,
		EventEnd:            in.Promotion.EventEnd,
		MemberCreateStart:   in.Promotion.MemberCreateStart,
		MemberCreateEnd:     in.Promotion.MemberCreateEnd,
		CurrencyCode:        in.Promotion.CurrencyCode,
		TypeList:            in.Promotion.TypeList,
		Sort:                in.Promotion.Sort,
		DailyPromotionLimit: jsonData,
		ImageLink:           in.Promotion.ImageLink,
		Title:               in.Promotion.Title,
		Description:         in.Promotion.Description,
		GameTypeList:        upsertGameTypes,
		Mode:                in.Promotion.Mode,
		Join:                in.Promotion.Join,
	}
	update := &model.RegisterPromotion{
		Id:                             registerPromo.Id,
		PromotionId:                    promo.Id,
		UpdaterId:                      in.UpdaterId,
		Promotion:                      promo,
		RegisterPromotionConditionList: upsertConditions,
	}

	args := &db.BulkUpdateRegisterArgs{
		Promotion:            update,
		DeleteConditions:     deleteConditions,
		DeleteCondCurrencies: deleteCondCurrencies,
		DeleteGameTypes:      deleteGameTypes,
	}
	err = l.svcCtx.Dao.RegisterPromotionDao().BulkUpdates(l.ctx, args)
	if err != nil {
		return &promotion.UpdateRegisterPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	go l.RecordOperationLog(registerPromo, update, in.Promotion.CompanyId)

	return &promotion.UpdateRegisterPromotionResponse{BaseResp: successResp(), RegisterPromotion: dto.RegisterPromotionDto(registerPromo)}, nil
}

func (l *UpdateRegisterPromotionLogic) getConditionUpdateDetails(in []*promotion.RegisterPromotionConditionUpdate, promo *model.RegisterPromotion) ([]model.RegisterPromotionCondition, []model.RegisterPromotionCondition, []model.RegisterConditionCurrency) {
	upsertConditions := make([]model.RegisterPromotionCondition, 0)
	deleteConditions := make([]model.RegisterPromotionCondition, 0)
	deleteCondCurrencies := make([]model.RegisterConditionCurrency, 0)

	prevConditionMap := make(map[int64]model.RegisterPromotionCondition)
	prevCondCurrencyMap := make(map[int64]model.RegisterConditionCurrency)
	for _, c := range promo.RegisterPromotionConditionList {
		prevConditionMap[c.Id] = c
		for _, currencyInfo := range c.CurrencyAmountInfoList {
			prevCondCurrencyMap[currencyInfo.Id] = currencyInfo
		}
	}

	for _, c := range in {
		upsertCondCurrencies := make([]model.RegisterConditionCurrency, 0)
		for _, currencyInfo := range c.RegisterPromotionConditionCurrencyList {
			upsertCondCurrencies = append(upsertCondCurrencies, model.RegisterConditionCurrency{
				Id:              currencyInfo.Id,
				ConditionId:     c.Id,
				Currency:        currencyInfo.Currency,
				PromotionStable: decimal.NewFromInt(currencyInfo.PromotionStable),
			})
			if _, ok := prevCondCurrencyMap[currencyInfo.Id]; ok {
				delete(prevCondCurrencyMap, currencyInfo.Id)
			}
		}

		upsertConditions = append(upsertConditions, model.RegisterPromotionCondition{
			Id:                                   c.Id,
			PromotionReferId:                     promo.Id,
			MemberCreateStart:                    c.MemberCreateStart,
			MemberCreateEnd:                      c.MemberCreateEnd,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(c.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               upsertCondCurrencies,
		})

		if _, ok := prevConditionMap[c.Id]; ok {
			delete(prevConditionMap, c.Id)
		}
	}

	for _, c := range prevConditionMap {
		deleteConditions = append(deleteConditions, c)
	}
	for _, c := range prevCondCurrencyMap {
		deleteCondCurrencies = append(deleteCondCurrencies, c)
	}
	return upsertConditions, deleteConditions, deleteCondCurrencies
}

func (l *UpdateRegisterPromotionLogic) validatePromotionRequest(in *promotion.UpdateRegisterPromotionRequest, promo *model.RegisterPromotion) *promotion.BaseResponse {
	if promo.Promotion.Key != int32(promotion.PromotionType_PromotionTypeRegister) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &promo.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime

	if len(in.Promotion.CurrencyCode) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	if resp := l.validatePromotionConditions(in.RegisterPromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	if !isPromotionValid(in.RegisterPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeRegister) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeRegister)),
		db.PromotionCompanyScope(in.Promotion.CompanyId),
		db.NotIdScope(promo.Promotion.Id))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	if count > 0 {
		return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	}

	count, err = l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionTitleScope(in.Promotion.Title),
		db.PromotionCompanyScope(in.Promotion.CompanyId),
		db.NotIdScope(promo.Promotion.Id))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	if count > 0 {
		return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	}
	return nil
}

func (l *UpdateRegisterPromotionLogic) validatePromotionConditions(in []*promotion.RegisterPromotionConditionUpdate, currencies []string) *promotion.BaseResponse {
	for _, condition := range in {
		if condition.MemberCreateEnd <= condition.MemberCreateStart {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}

		currencyInfoMap := make(map[string]*promotion.RegisterPromotionConditionCurrencyUpdate)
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

func (l *UpdateRegisterPromotionLogic) getGameTypeUpdateDetails(in *promotion.UpdateRegisterPromotionRequest, promo *model.RegisterPromotion) ([]model.GameType, []model.GameType) {
	prevGameTypeMap := make(map[int64]model.GameType)
	for _, g := range promo.Promotion.GameTypeList {
		prevGameTypeMap[g.Id] = g
	}
	upsertGameTypes := make([]model.GameType, 0)
	deleteGameTypes := make([]model.GameType, 0)
	for _, g := range in.Promotion.GameTypes {
		upsertGameTypes = append(upsertGameTypes, model.GameType{
			Id:          g.Id,
			PromotionId: promo.Id,
			Type:        g.Type,
			SubType:     g.SubType,
		})

		if _, ok := prevGameTypeMap[g.Id]; ok {
			delete(prevGameTypeMap, g.Id)
		}
	}
	for _, g := range prevGameTypeMap {
		deleteGameTypes = append(deleteGameTypes, g)
	}
	return upsertGameTypes, deleteGameTypes
}

func (l *UpdateRegisterPromotionLogic) RecordOperationLog(original *model.RegisterPromotion, updated *model.RegisterPromotion, targetUserId int64) error {
	originJson, _ := json.Marshal(original)
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := fetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_UPDATE),
		ActionContent:   "更新活动/注册送",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdateRegisterPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

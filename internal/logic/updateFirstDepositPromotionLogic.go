package logic

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/promotion/instrument"
	"gorm.io/datatypes"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateFirstDepositPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateFirstDepositPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateFirstDepositPromotionLogic {
	return &UpdateFirstDepositPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateFirstDepositPromotionLogic) validatePromotionRequest(in *promotion.UpdateFirstDepositPromotionRequest, promo *model.FirstDepositPromotion) *promotion.BaseResponse {
	//活动设置新加的校验逻辑
	if in.Id == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &promo.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime

	if len(in.Promotion.CurrencyCode) == 0 {
		return packageBaseResponse(svcErr.SvcErrorCurrencyCodeIsNone, svcErr.ErrorCurrencyCodeIsNone)
	}
	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	if resp := l.validateConditions(in.FirstDepositPromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	if res := checkPromotionValid(in.FirstDepositPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeFirstDeposit); res != nil {
		return res
	}

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeIsInvalid, svcErr.ErrorMemberTimeIsInvalid)
	}

	if in.Promotion.MemberCreateStart >= in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeAfterEventTime, svcErr.ErrorMemberTimeAfterEventTime)
	}

	// 允许活动多开，不再检查是否存在时间上的冲突
	//count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
	//	db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
	//	db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeFirstDeposit)),
	//	db.PromotionCompanyScope(in.Promotion.CompanyId),
	//	db.NotIdScope(promo.Promotion.Id))
	//if err != nil {
	//	return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	//}
	//if count > 0 {
	//	return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	//}

	return nil
}

func (l *UpdateFirstDepositPromotionLogic) validateConditions(in []*promotion.FirstDepositPromotionConditionUpdate, currencies []string) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	for _, condition := range in {
		currencyInfoMap := make(map[string]*promotion.FirstDepositPromotionConditionCurrencyUpdate)
		for _, info := range condition.FirstDepositPromotionConditionCurrencyList {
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

		for _, currencyCond := range condition.FirstDepositPromotionConditionCurrencyList {
			if currencyCond.PromotionStable > 0 && condition.PromotionPercent > 0 { //固定优惠不能和比例优惠同时存在
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			}
		}
	}

	return nil
}

func (l *UpdateFirstDepositPromotionLogic) UpdateFirstDepositPromotion(in *promotion.UpdateFirstDepositPromotionRequest) (*promotion.CreateFirstDepositPromotionResponse, error) {
	// 找到当前的活动，找不到则失败
	firstDepositPromotion, err := l.svcCtx.Dao.FirstDepositPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		l.Logger.Errorf("UpdateFirstDepositPromotion found exist promotion error! in(%+v) err(%+v)", in, err)
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if resp := l.validatePromotionRequest(in, firstDepositPromotion); resp != nil {
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: resp}, nil
	}

	prom := model.Promotion{
		Id:                   firstDepositPromotion.PromotionId,
		Key:                  int32(promotion.PromotionType_PromotionTypeFirstDeposit),
		CompanyId:            in.Promotion.CompanyId,
		EventStart:           in.Promotion.EventStart,
		EventEnd:             in.Promotion.EventEnd,
		MemberCreateStart:    in.Promotion.MemberCreateStart,
		MemberCreateEnd:      in.Promotion.MemberCreateEnd,
		CurrencyCode:         in.Promotion.CurrencyCode,
		TypeList:             in.Promotion.TypeList,
		BankTypeList:         in.Promotion.BankTypeList,
		Sort:                 in.Promotion.Sort,
		GameTypeList:         make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		RequireEveryCurrency: in.Promotion.RequireEveryCurrency,
		Mode:                 in.Promotion.Mode,
		Join:                 in.Promotion.Join,
		Extra:                datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
		MemberType:           instrument.TransformMemberTypeToSingle(in.Promotion.MemberTypes),
		ShowSwitch:           in.Promotion.ShowSwitch,
	}

	//统计已经失效的的GameType
	existGameTypeIds := make(map[int64]struct{})
	disableGameTypeIds := make([]int64, 0, 1)
	for _, v := range in.Promotion.GameTypes {
		existGameTypeIds[v.Id] = struct{}{}
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Id:          v.Id,
			PromotionId: prom.Id,
			CategoryKey: v.CategoryKey,
			GameTypeKey: v.GameTypeKey,
		})
	}
	for _, v := range firstDepositPromotion.Promotion.GameTypeList {
		if _, ok := existGameTypeIds[v.Id]; !ok {
			disableGameTypeIds = append(disableGameTypeIds, v.Id)
		}
	}

	existConditionIds := make(map[int64]struct{})
	disableConditionIds := make([]int64, 0, 1)
	existCurrencyIds := make(map[int64]struct{})
	disableCurrencyIds := make([]int64, 0, 1)
	// todo: 金额和优惠时间范围都应当递增趋势
	conditionList := make([]model.FirstDepositPromotionCondition, 0, len(in.FirstDepositPromotionConditionList))
	for _, condition := range in.FirstDepositPromotionConditionList {
		conditionCurrencies := make([]model.FirstDepositConditionCurrency, 0, len(condition.FirstDepositPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.FirstDepositPromotionConditionCurrencyList {
			conditionCurrencies = append(conditionCurrencies, model.FirstDepositConditionCurrency{
				Id:                currencyInfo.Id,
				ConditionId:       currencyInfo.ConditionId,
				Currency:          currencyInfo.Currency,
				AmountRequire:     decimal.NewFromInt(currencyInfo.AmountRequire),
				PromotionStable:   decimal.NewFromInt(currencyInfo.PromotionStable),
				PromotionMaxLimit: decimal.NewFromInt(currencyInfo.PromotionMaxLimit),
			})

			if currencyInfo.Id != 0 {
				existCurrencyIds[currencyInfo.Id] = struct{}{}
			}
		}
		conditionList = append(conditionList, model.FirstDepositPromotionCondition{
			Id:                                   condition.Id,
			PromotionReferId:                     firstDepositPromotion.Id,
			PromotionPercent:                     decimal.NewFromInt32(condition.PromotionPercent),
			CashRequireAmountFlowMultiplier:      decimal.NewFromInt32(condition.CashRequireAmountFlowMultiplier),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               conditionCurrencies,
		})
		if condition.Id != 0 {
			existConditionIds[condition.Id] = struct{}{}
		}
	}

	for _, v := range firstDepositPromotion.FirstDepositPromotionConditionList {
		if _, ok := existConditionIds[v.Id]; !ok {
			disableConditionIds = append(disableConditionIds, v.Id)
		}
	}

	for _, v := range firstDepositPromotion.FirstDepositPromotionConditionList {
		for _, c := range v.CurrencyAmountInfoList {
			if _, ok := existCurrencyIds[c.Id]; !ok {
				disableCurrencyIds = append(disableCurrencyIds, c.Id)
			}
		}
	}

	m := &model.FirstDepositPromotion{
		Id:                                 firstDepositPromotion.Id,
		PromotionId:                        prom.Id,
		Promotion:                          prom,
		FirstDepositPromotionConditionList: conditionList,
		DepositConfigIdList:                in.DepositConfigIdList,
		Extra:                              datatypes.NewJSONType(model.FirstDepositPromotionExtra{LimitAmountFlow: in.LimitAmountFlow}),
	}

	err = l.svcCtx.Dao.PromotionReferDao().UpdateFirstDeposit(l.ctx, m, disableGameTypeIds, disableConditionIds, disableCurrencyIds)
	if err != nil {
		l.Errorf("update first deposit promotion err: %+v", err)
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	promotionGameTypeSync(l.ctx, l.svcCtx.Kafka, prom)

	// 记录操作日志
	go l.RecordOperationLog(firstDepositPromotion, m, in.Promotion.CompanyId)

	return &promotion.CreateFirstDepositPromotionResponse{BaseResp: successResp(), FirstDepositPromotion: dto.FirstDepositPromotionDto(m)}, nil
}

func (l *UpdateFirstDepositPromotionLogic) RecordOperationLog(original *model.FirstDepositPromotion, updated *model.FirstDepositPromotion, targetUserId int64) error {
	originJson, _ := json.Marshal(original)
	updatedJson, _ := json.Marshal(updated)

	(&model.FirstDepositPromotion{}).SliceFieldDistinct(original, updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_UPDATE),
		ActionContent:   "更新活动/首存送",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdateFirstDepositPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

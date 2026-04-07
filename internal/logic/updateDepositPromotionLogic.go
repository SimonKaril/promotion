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
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateDepositPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateDepositPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateDepositPromotionLogic {
	return &UpdateDepositPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateDepositPromotionLogic) validatePromotionRequest(in *promotion.UpdateDepositPromotionRequest, promo *model.DepositPromotion) *promotion.BaseResponse {
	if promo.Promotion.Key != int32(promotion.PromotionType_PromotionTypeDeposit) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &promo.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeIsInvalid, svcErr.ErrorMemberTimeIsInvalid)
	}

	if in.Promotion.MemberCreateStart >= in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeAfterEventTime, svcErr.ErrorMemberTimeAfterEventTime)
	}
	if len(in.Promotion.CurrencyCode) == 0 {
		return packageBaseResponse(svcErr.SvcErrorCurrencyCodeIsNone, svcErr.ErrorCurrencyCodeIsNone)
	}
	// 货币去重
	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	// 校验货币和每日活动限制是否一致
	currencySeen := make(map[string]bool)
	for _, c := range in.Promotion.CurrencyCode {
		if _, ok := in.Promotion.DailyPromotionLimit[c]; !ok {
			return packageBaseResponse(svcErr.SvcErrorPromotionLimitCurrencyIsNotEqualCurrency, svcErr.ErrorPromotionLimitCurrencyIsNotEqualCurrency)
		}
		currencySeen[c] = false
	}
	for c := range in.Promotion.DailyPromotionLimit {
		// 禁止多余货币
		if _, ok := currencySeen[c]; !ok {
			return packageBaseResponse(svcErr.SvcErrorPromotionLimitCurrencyIsNotEqualCurrency, svcErr.ErrorPromotionLimitCurrencyIsNotEqualCurrency)
		} else {
			currencySeen[c] = true
		}
	}
	// 禁止缺少货币
	for _, seen := range currencySeen {
		if !seen {
			return packageBaseResponse(svcErr.SvcErrorPromotionLimitCurrencyIsNotEqualCurrency, svcErr.ErrorPromotionLimitCurrencyIsNotEqualCurrency)
		}
	}

	if resp := l.validatePromoteConditions(in.DepositPromotionConditionList, in.Promotion.CurrencyCode, in.Promotion); resp != nil {
		return resp
	}

	if res := checkPromotionValid(in.DepositPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeDeposit); res != nil {
		return res
	}
	// 如果是更新活动，则不需要检查活动时间冲突
	//count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
	//	db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
	//	db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeDeposit)),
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

func (l *UpdateDepositPromotionLogic) validatePromoteConditions(in []*promotion.DepositPromotionConditionUpdate, currencies []string, prom types.AbstractPromotion) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	// 先对第一个条件的所有货币信息进行判断
	currencyInfoMap := make(map[string]*promotion.DepositPromotionConditionCurrencyUpdate)
	for _, info := range in[0].DepositPromotionConditionCurrencyList {
		// 禁止同一种货币重复配置
		if _, ok := currencyInfoMap[info.Currency]; ok {
			return packageBaseResponse(svcErr.SvcErrorCurrencyIsDuplicate, svcErr.ErrorCurrencyIsDuplicate)
		}
		currencyInfoMap[info.Currency] = info
	}
	// 判断货币信息是否完整
	if len(currencyInfoMap) != len(currencies) {
		return packageBaseResponse(svcErr.SvcErrorCurrencyIsNotIntact, svcErr.ErrorCurrencyIsNotIntact)
	}
	// 对第一个条件中第一个货币信息进行判断
	currencyInfo := currencyInfoMap[currencies[0]]
	isTotalAmountRequire, isAmountRequire := currencyInfo.TotalAmountRequire > 0, currencyInfo.AmountRequire > 0
	// 累计金额和单笔金额有且仅有一个存在
	if (!isTotalAmountRequire && !isAmountRequire) || isTotalAmountRequire && isAmountRequire {
		return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
	}
	// 如果 currency 是单笔送 但 condition 中的条件却表示的是 充满送
	if in[0].TotalAmountRequireDateRangeLimit > 0 && isAmountRequire {
		return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
	}
	// 如果 currency 是充满送 但 condition 中的条件却表示的是 单笔送
	if in[0].TotalAmountRequireDateRangeLimit == 0 && isTotalAmountRequire {
		return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
	}
	if isTotalAmountRequire && prom.GetMode() == promotion.PromotionMode_PromotionModeGame { //作为游戏活动时只支持单笔送
		return packageBaseResponse(svcErr.SvcErrorGamePromotionIsNotSupportTotalAmount, svcErr.ErrorGamePromotionIsNotSupportTotalAmount)
	}
	// 对其他货币信息进行一致性判断
	for i := 1; i < len(currencies); i++ {
		currencyInfo = currencyInfoMap[currencies[i]]
		if isTotalAmountRequire != (currencyInfo.TotalAmountRequire > 0) || isAmountRequire != (currencyInfo.AmountRequire > 0) {
			return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
		}
	}
	// 对其他条件进行判断
	for i := 1; i < len(in); i++ {
		// 重置currencyInfoMap
		currencyInfoMap = make(map[string]*promotion.DepositPromotionConditionCurrencyUpdate)
		for _, info := range in[0].DepositPromotionConditionCurrencyList {
			if _, ok := currencyInfoMap[info.Currency]; ok {
				return packageBaseResponse(svcErr.SvcErrorCurrencyIsDuplicate, svcErr.ErrorCurrencyIsDuplicate)
			}
			currencyInfoMap[info.Currency] = info
		}
		// 判断该条件货币信息是否完整
		if len(currencyInfoMap) != len(currencies) {
			return packageBaseResponse(svcErr.SvcErrorCurrencyIsNotIntact, svcErr.ErrorCurrencyIsNotIntact)
		}
		// 判断该条件货币信息累计金额/单笔金额要求是否一致
		for _, currency := range currencies {
			currencyInfo = currencyInfoMap[currency]
			if isTotalAmountRequire != (currencyInfo.TotalAmountRequire > 0) || isAmountRequire != (currencyInfo.AmountRequire > 0) {
				return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
			}
		}
		//比例优惠
		for _, currencyCond := range in[i].DepositPromotionConditionCurrencyList {
			promotionPercent, _ := decimal.NewFromString(in[i].PromotionPercent)
			if currencyCond.PromotionStable > 0 && promotionPercent.GreaterThan(decimal.Zero) {
				//固定优惠不能和比例优惠同时存在
				return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
			}
		}
	}
	return nil
}

func (l *UpdateDepositPromotionLogic) UpdateDepositPromotion(in *promotion.UpdateDepositPromotionRequest) (*promotion.CreateDepositPromotionResponse, error) {
	// 找到当前的活动，找不到则失败
	depositPromotion, err := l.svcCtx.Dao.DepositPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		l.Errorf("UpdateDepositPromotion found exist promotion error! in(%+v) err(%+v)", in, err)
		return &promotion.CreateDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if resp := l.validatePromotionRequest(in, depositPromotion); resp != nil {
		return &promotion.CreateDepositPromotionResponse{
			BaseResp: resp,
		}, nil
	}

	jsonData, _ := json.Marshal(in.Promotion.DailyPromotionLimit)

	prom := model.Promotion{
		Id:                  depositPromotion.PromotionId,
		Key:                 int32(promotion.PromotionType_PromotionTypeDeposit),
		CompanyId:           in.Promotion.CompanyId,
		EventStart:          in.Promotion.EventStart,
		EventEnd:            in.Promotion.EventEnd,
		MemberCreateStart:   in.Promotion.MemberCreateStart,
		MemberCreateEnd:     in.Promotion.MemberCreateEnd,
		CurrencyCode:        in.Promotion.CurrencyCode,
		TypeList:            in.Promotion.TypeList,
		BankTypeList:        in.Promotion.BankTypeList,
		Sort:                in.Promotion.Sort,
		DailyPromotionLimit: jsonData,
		GameTypeList:        make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Mode:                in.Promotion.Mode,
		Join:                in.Promotion.Join,
		Extra:               datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
		MemberType:          instrument.TransformMemberTypeToSingle(in.Promotion.MemberTypes),
		ShowSwitch:          in.Promotion.ShowSwitch,
	}
	//统计已经失效的的GameType
	existGameTypeIds := make(map[int64]struct{})
	disableGameTypeIds := make([]int64, 0, 1)
	for _, v := range in.Promotion.GameTypes {
		if v.Id != 0 {
			existGameTypeIds[v.Id] = struct{}{}
		}
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Id:          v.Id,
			PromotionId: prom.Id,
			CategoryKey: v.CategoryKey,
			GameTypeKey: v.GameTypeKey,
		})
	}
	for _, v := range depositPromotion.Promotion.GameTypeList {
		if _, ok := existGameTypeIds[v.Id]; !ok {
			disableGameTypeIds = append(disableGameTypeIds, v.Id)
		}
	}

	existConditionIds := make(map[int64]struct{})
	disableConditionIds := make([]int64, 0, 1)
	existCurrencyIds := make(map[int64]struct{})
	disableCurrencyIds := make([]int64, 0, 1)
	//统计已经失效的的DepositPromotionCondition和DepositConditionCurrency
	depositPromotionConditionList := make([]model.DepositPromotionCondition, 0, len(in.DepositPromotionConditionList))
	for _, condition := range in.DepositPromotionConditionList {
		// todo 金额相关的字段重构成PromotionConditionCurrency
		conditionCurrencies := make([]model.DepositConditionCurrency, 0, len(condition.DepositPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.DepositPromotionConditionCurrencyList {
			conditionCurrencies = append(conditionCurrencies, model.DepositConditionCurrency{
				Id:                 currencyInfo.Id,
				ConditionId:        currencyInfo.ConditionId,
				Currency:           currencyInfo.Currency,
				TotalAmountRequire: decimal.NewFromInt(currencyInfo.TotalAmountRequire),
				AmountRequire:      decimal.NewFromInt(currencyInfo.AmountRequire),
				PromotionStable:    decimal.NewFromInt(currencyInfo.PromotionStable),
				PromotionMaxLimit:  decimal.NewFromInt(currencyInfo.PromotionMaxLimit),
			})
			if currencyInfo.Id != 0 {
				existCurrencyIds[currencyInfo.Id] = struct{}{}
			}
		}
		promotionPercent, _ := decimal.NewFromString(condition.PromotionPercent)
		depositPromotionConditionList = append(depositPromotionConditionList, model.DepositPromotionCondition{
			Id:                                   condition.Id,
			PromotionReferId:                     depositPromotion.Id,
			TotalAmountRequireDateRangeLimit:     condition.TotalAmountRequireDateRangeLimit,
			PromotionPercent:                     promotionPercent.Truncate(2),
			CashRequireAmountFlowMultiplier:      decimal.NewFromInt32(condition.CashRequireAmountFlowMultiplier),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			PromotionDateRangeLimit:              condition.PromotionDateRangeLimit,
			PromotionTimesLimit:                  condition.PromotionTimesLimit,
			CurrencyAmountInfoList:               conditionCurrencies,
		})
		if condition.Id != 0 {
			existConditionIds[condition.Id] = struct{}{}
		}
	}

	for _, v := range depositPromotion.DepositPromotionConditionList {
		if _, ok := existConditionIds[v.Id]; !ok {
			disableConditionIds = append(disableConditionIds, v.Id)
		}
	}

	for _, v := range depositPromotion.DepositPromotionConditionList {
		for _, c := range v.CurrencyAmountInfoList {
			if _, ok := existCurrencyIds[c.Id]; !ok {
				disableCurrencyIds = append(disableCurrencyIds, c.Id)
			}
		}
	}

	m := &model.DepositPromotion{
		Id:                            depositPromotion.Id,
		PromotionId:                   prom.Id,
		Promotion:                     prom,
		DepositPromotionConditionList: depositPromotionConditionList,
		DepositConfigIdList:           in.DepositConfigIdList,
		UpdaterId:                     in.UpdaterId,
		Extra:                         datatypes.NewJSONType(model.DepositPromotionExtra{LimitAmountFlow: in.LimitAmountFlow}),
	}

	err = l.svcCtx.Dao.PromotionReferDao().UpdateDeposit(l.ctx, m, disableGameTypeIds, disableConditionIds, disableCurrencyIds)
	if err != nil {
		l.Errorf("update deposit promotion err: %+v", err)
		return &promotion.CreateDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	promotionGameTypeSync(l.ctx, l.svcCtx.Kafka, prom)
	go l.RecordOperationLog(depositPromotion, m, in.Promotion.CompanyId)

	return &promotion.CreateDepositPromotionResponse{BaseResp: successResp(), DepositPromotion: dto.DepositPromotionDto(m)}, nil
}

func (l *UpdateDepositPromotionLogic) RecordOperationLog(original *model.DepositPromotion, updated *model.DepositPromotion, targetUserId int64) error {
	originJson, _ := json.Marshal(original)
	updatedJson, _ := json.Marshal(updated)

	(&model.DepositPromotion{}).SliceFieldDistinct(original, updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_UPDATE),
		ActionContent:   "更新活动/充值送",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdateDepositPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

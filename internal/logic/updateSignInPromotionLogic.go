package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/types"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateSignInPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateSignInPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateSignInPromotionLogic {
	return &UpdateSignInPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateSignInPromotionLogic) UpdateSignInPromotion(in *promotion.UpdateSignInPromotionRequest) (*promotion.UpdateSignInPromotionResponse, error) {
	res := &promotion.UpdateSignInPromotionResponse{BaseResp: successResp()}

	originProm, err := l.svcCtx.Dao.SignInPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if resp := l.validatePromotionRequest(in, originProm); resp != nil {
		return &promotion.UpdateSignInPromotionResponse{
			BaseResp: resp,
		}, nil
	}

	prom := model.Promotion{
		Id:                originProm.PromotionId,
		Key:               int32(promotion.PromotionType_PromotionTypeSignIn),
		CompanyId:         originProm.Promotion.CompanyId,
		EventStart:        in.Promotion.EventStart,
		EventEnd:          in.Promotion.EventEnd,
		MemberCreateStart: in.Promotion.MemberCreateStart,
		MemberCreateEnd:   in.Promotion.MemberCreateEnd,
		CurrencyCode:      in.Promotion.CurrencyCode,
		TypeList:          in.Promotion.TypeList,
		BankTypeList:      in.Promotion.BankTypeList,
		Sort:              in.Promotion.Sort,
		GameTypeList:      make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Mode:              originProm.Promotion.Mode,
		Join:              originProm.Promotion.Join,
		Extra:             datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
	}
	existConditionIds := make(map[int64]struct{})
	disableConditionIds := make([]int64, 0, 1)
	existCurrencyIds := make(map[int64]struct{})
	disableCurrencyIds := make([]int64, 0, 1)
	//统计已经失效的的DepositPromotionCondition和DepositConditionCurrency
	SignInPromotionConditionList := make([]model.SignInPromotionCondition, 0, len(in.SignInPromotionConditionList))
	for _, condition := range in.SignInPromotionConditionList {
		conditionCurrencies := make([]model.SignInConditionCurrency, 0, len(condition.SignInPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.SignInPromotionConditionCurrencyList {
			totalAmountRequire, _ := decimal.NewFromString(currencyInfo.TotalAmountRequire)
			amountRequire, _ := decimal.NewFromString(currencyInfo.AmountRequire)
			totalFlowAmountRequire, _ := decimal.NewFromString(currencyInfo.TotalFlowAmountRequire)
			promotionStable, _ := decimal.NewFromString(currencyInfo.PromotionStable)
			conditionCurrencies = append(conditionCurrencies, model.SignInConditionCurrency{
				Id:                     currencyInfo.Id,
				ConditionId:            currencyInfo.ConditionId,
				Currency:               currencyInfo.Currency,
				TotalAmountRequire:     totalAmountRequire,
				AmountRequire:          amountRequire,
				TotalFlowAmountRequire: totalFlowAmountRequire,
				PromotionStable:        promotionStable,
				Extra: datatypes.NewJSONType(model.SignInConditionCurrencyExtra{
					PromotionRequireAmountFlowMultiplier: currencyInfo.PromotionRequireAmountFlowMultiplier,
				}),
			})
			if currencyInfo.Id != 0 {
				existCurrencyIds[currencyInfo.Id] = struct{}{}
			}
		}
		SignInPromotionConditionList = append(SignInPromotionConditionList, model.SignInPromotionCondition{
			Id:                               condition.Id,
			PromotionReferId:                 originProm.Id,
			TotalAmountRequireDateRangeLimit: condition.TotalAmountRequireDateRangeLimit,
			CurrencyAmountInfoList:           conditionCurrencies,
		})
		if condition.Id != 0 {
			existConditionIds[condition.Id] = struct{}{}
		}
	}

	for _, v := range originProm.SignInPromotionConditionList {
		if _, ok := existConditionIds[v.Id]; !ok {
			disableConditionIds = append(disableConditionIds, v.Id)
		}
	}

	for _, v := range originProm.SignInPromotionConditionList {
		for _, c := range v.CurrencyAmountInfoList {
			if _, ok := existCurrencyIds[c.Id]; !ok {
				disableCurrencyIds = append(disableCurrencyIds, c.Id)
			}
		}
	}

	m := &model.SignInPromotion{
		Id:                           originProm.Id,
		Promotion:                    prom,
		SignInPromotionConditionList: SignInPromotionConditionList,
		UpdaterId:                    in.UpdaterId,
		Extra: datatypes.NewJSONType(model.SignInPromotionExtra{
			ShowOnHome:               in.ShowOnHome,
			SignInPeriod:             originProm.Extra.Data().SignInPeriod,
			ManualSignIn:             originProm.Extra.Data().ManualSignIn,
			AvailableReceiptDayLimit: in.AvailableReceiptDayLimit,
		}),
	}

	err = l.svcCtx.Dao.SignInPromotionDao().Update(l.ctx, m, disableConditionIds, disableCurrencyIds)
	if err != nil {
		l.Errorf("Update SignIn promotion err: %+v", err)
		return &promotion.UpdateSignInPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	l.RecordOperationLog(originProm, m, in.Promotion.CompanyId)
	res.SignInPromotion = dto.SignInPromotionDto(m)

	return res, nil
}

func (l *UpdateSignInPromotionLogic) validatePromotionRequest(in *promotion.UpdateSignInPromotionRequest, promo *model.SignInPromotion) *promotion.BaseResponse {
	if promo.Promotion.Key != int32(promotion.PromotionType_PromotionTypeSignIn) {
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
	in.Promotion.CurrencyCode = utils.UniqueSlice(in.Promotion.CurrencyCode)
	if resp := l.validatePromoteConditions(in.SignInPromotionConditionList, in.Promotion.CurrencyCode, in.Promotion); resp != nil {
		return resp
	}

	if res := checkPromotionValid(in.SignInPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeSignIn); res != nil {
		return res
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeSignIn)),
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

func (l *UpdateSignInPromotionLogic) validatePromoteConditions(in []*promotion.SignInPromotionCondition, currencies []string, prom types.AbstractPromotion) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorConditionIsInvalid, svcErr.ErrorConditionIsInvalid)
	}
	// 校验货币和优惠条件是否一致
	currencySeen := utils.UniqueSet(currencies)
	for _, cond := range in {
		if len(cond.SignInPromotionConditionCurrencyList) != len(currencySeen) {
			return packageBaseResponse(svcErr.SvcErrorCurrencyIsNotIntact, svcErr.ErrorCurrencyIsNotIntact)
		}
		for _, currencyCond := range cond.SignInPromotionConditionCurrencyList {
			totalAmountRequireDecimal, _ := decimal.NewFromString(currencyCond.TotalAmountRequire)
			amountRequireDecimal, _ := decimal.NewFromString(currencyCond.AmountRequire)
			isTotalAmountRequire, isAmountRequire := totalAmountRequireDecimal.GreaterThan(decimal.Zero), amountRequireDecimal.GreaterThan(decimal.Zero)
			// 累计金额和单笔金额有且仅有一个存在
			if (!isTotalAmountRequire && !isAmountRequire) || isTotalAmountRequire && isAmountRequire {
				return packageBaseResponse(svcErr.SvcErrorConditionIsConflict, svcErr.ErrorConditionIsConflict)
			}
			if _, ok := currencySeen[currencyCond.Currency]; ok {
				continue
			}
			return packageBaseResponse(svcErr.SvcErrorCurrencyIsNotIntact, svcErr.ErrorCurrencyIsNotIntact)
		}
	}

	return nil
}

func (l *UpdateSignInPromotionLogic) RecordOperationLog(origin, updated *model.SignInPromotion, targetUserId int64) {
	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        origin,
		Updated:       updated,
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "活动设置",
		ActionContent: "更新活动/签到送",
		RpcApi:        "promotion.UpdateSignInPromotion",
		TargetUserId:  targetUserId,
	})
}

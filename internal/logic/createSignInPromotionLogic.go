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
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateSignInPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateSignInPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateSignInPromotionLogic {
	return &CreateSignInPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateSignInPromotionLogic) CreateSignInPromotion(in *promotion.CreateSignInPromotionRequest) (*promotion.CreateSignInPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateSignInPromotionResponse{
			BaseResp: resp,
		}, nil
	}
	res := &promotion.CreateSignInPromotionResponse{BaseResp: successResp()}

	prom := model.Promotion{
		Key:               int32(promotion.PromotionType_PromotionTypeSignIn),
		CompanyId:         in.Promotion.CompanyId,
		EventStart:        in.Promotion.EventStart,
		EventEnd:          in.Promotion.EventEnd,
		MemberCreateStart: in.Promotion.MemberCreateStart,
		MemberCreateEnd:   in.Promotion.MemberCreateEnd,
		CurrencyCode:      in.Promotion.CurrencyCode,
		TypeList:          in.Promotion.TypeList,
		BankTypeList:      in.Promotion.BankTypeList,
		Sort:              in.Promotion.Sort,
		GameTypeList:      make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Mode:              promotion.PromotionMode_PromotionModeCash,
		Join:              in.Promotion.Join,
		Extra:             datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
	}

	SignInPromotionConditionList := make([]model.SignInPromotionCondition, 0, len(in.SignInPromotionConditionList))
	for _, condition := range in.SignInPromotionConditionList {
		promotionRequireAmountFlowMultiplier, _ := decimal.NewFromString(condition.PromotionRequireAmountFlowMultiplier)
		promotionStable, _ := decimal.NewFromString(condition.PromotionStable)

		conditionCurrencies := make([]model.SignInConditionCurrency, 0, len(condition.SignInPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.SignInPromotionConditionCurrencyList {
			totalAmountRequire, _ := decimal.NewFromString(currencyInfo.TotalAmountRequire)
			amountRequire, _ := decimal.NewFromString(currencyInfo.AmountRequire)
			totalFlowAmountRequire, _ := decimal.NewFromString(currencyInfo.TotalFlowAmountRequire)

			conditionCurrencies = append(conditionCurrencies, model.SignInConditionCurrency{
				Currency:               currencyInfo.Currency,
				TotalAmountRequire:     totalAmountRequire,
				AmountRequire:          amountRequire,
				TotalFlowAmountRequire: totalFlowAmountRequire,
				PromotionStable:        promotionStable,
			})
		}
		SignInPromotionConditionList = append(SignInPromotionConditionList, model.SignInPromotionCondition{
			TotalAmountRequireDateRangeLimit:     condition.TotalAmountRequireDateRangeLimit,
			PromotionRequireAmountFlowMultiplier: promotionRequireAmountFlowMultiplier,
			CurrencyAmountInfoList:               conditionCurrencies,
		})
	}

	m := &model.SignInPromotion{
		Promotion:                    prom,
		SignInPromotionConditionList: SignInPromotionConditionList,
		CreatorId:                    in.CreatorId,
		Extra: datatypes.NewJSONType(model.SignInPromotionExtra{
			ShowOnHome:               in.ShowOnHome,
			SignInPeriod:             in.SignInPeriod,
			ManualSignIn:             in.ManualSignIn,
			AvailableReceiptDayLimit: in.AvailableReceiptDayLimit,
		}),
	}

	err := l.svcCtx.Dao.SignInPromotionDao().Create(l.ctx, m)
	if err != nil {
		l.Errorf("create SignIn promotion err: %+v", err)
		return &promotion.CreateSignInPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	l.RecordOperationLog(m, in.Promotion.CompanyId)
	res.SignInPromotion = dto.SignInPromotionDto(m)

	return res, nil
}

func (l *CreateSignInPromotionLogic) validatePromotionRequest(in *promotion.CreateSignInPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)
	}
	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeIsInvalid, svcErr.ErrorMemberTimeIsInvalid)
	}
	if in.Promotion.MemberCreateStart >= in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeAfterEventTime, svcErr.ErrorMemberTimeAfterEventTime)
	}
	if len(in.Promotion.CurrencyCode) == 0 {
		return packageBaseResponse(svcErr.SvcErrorCurrencyCodeIsNone, svcErr.ErrorCurrencyCodeIsNone)
	}
	if in.SignInPeriod == 0 {
		logx.WithContext(l.ctx).Errorf("param error: signInPeriod can't be zero")
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	for _, cond := range in.SignInPromotionConditionList {
		if in.SignInPeriod < cond.TotalAmountRequireDateRangeLimit {
			logx.WithContext(l.ctx).Errorf("param error: signInPromotionConditionList.TotalAmountRequireDateRangeLimit[%d] > in.SignInPeriod[%d", cond.TotalAmountRequireDateRangeLimit, in.SignInPeriod)
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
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
		db.PromotionCompanyScope(in.Promotion.CompanyId))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	if count > 0 {
		return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	}

	return nil
}

func (l *CreateSignInPromotionLogic) validatePromoteConditions(in []*promotion.SignInPromotionCondition, currencies []string, prom types.AbstractPromotion) *promotion.BaseResponse {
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

func (l *CreateSignInPromotionLogic) RecordOperationLog(updated *model.SignInPromotion, targetUserId int64) {
	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        &model.SignInPromotion{},
		Updated:       updated,
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "活动设置",
		ActionContent: "新增活动/签到送",
		RpcApi:        "promotion.CreateSignInPromotion",
		TargetUserId:  targetUserId,
	})
}

package logic

import (
	"context"
	"encoding/json"
	"time"

	"git.168tzi.com/cash/promotion/instrument"
	"gorm.io/datatypes"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"github.com/shopspring/decimal"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateFirstDepositPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateFirstDepositPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateFirstDepositPromotionLogic {
	return &CreateFirstDepositPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateFirstDepositPromotionLogic) validatePromotionRequest(in *promotion.CreateFirstDepositPromotionRequest) *promotion.BaseResponse {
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
	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	if resp := l.validateConditions(in.FirstDepositPromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}
	if res := checkPromotionValid(in.FirstDepositPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeFirstDeposit); res != nil {
		return res
	}

	/*
		允许活动多开，不再检查是否存在时间上的冲突
	*/
	//count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
	//	db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
	//	db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeFirstDeposit)),
	//	db.PromotionCompanyScope(in.Promotion.CompanyId))
	//if err != nil {
	//	return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	//}
	//if count > 0 {
	//	return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
	//}

	return nil
}

func (l *CreateFirstDepositPromotionLogic) validateConditions(in []*promotion.FirstDepositPromotionConditionCreate, currencies []string) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	for _, condition := range in {
		currencyInfoMap := make(map[string]*promotion.FirstDepositPromotionConditionCurrencyCreate)
		for _, info := range condition.FirstDepositPromotionConditionCurrencyList {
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

		for _, currencyCond := range condition.FirstDepositPromotionConditionCurrencyList {
			if currencyCond.PromotionStable > 0 && condition.PromotionPercent > 0 { //固定优惠不能和比例优惠同时存在
				return packageBaseResponse(svcErr.SvcErrorPromotionStableConflictPercent, svcErr.ErrorPromotionStableConflictPercent)
			}
		}
	}

	return nil
}

func (l *CreateFirstDepositPromotionLogic) CreateFirstDepositPromotion(in *promotion.CreateFirstDepositPromotionRequest) (*promotion.CreateFirstDepositPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: resp}, nil
	}
	prom := model.Promotion{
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

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			CategoryKey: v.CategoryKey,
			GameTypeKey: v.GameTypeKey,
		})
	}

	// todo: 金额和优惠时间范围都应当递增趋势
	conditionList := make([]model.FirstDepositPromotionCondition, 0, len(in.FirstDepositPromotionConditionList))
	for _, condition := range in.FirstDepositPromotionConditionList {
		conditionCurrencies := make([]model.FirstDepositConditionCurrency, 0, len(condition.FirstDepositPromotionConditionCurrencyList))
		for _, currencyInfo := range condition.FirstDepositPromotionConditionCurrencyList {
			conditionCurrencies = append(conditionCurrencies, model.FirstDepositConditionCurrency{
				Currency:          currencyInfo.Currency,
				AmountRequire:     decimal.NewFromInt(currencyInfo.AmountRequire),
				PromotionStable:   decimal.NewFromInt(currencyInfo.PromotionStable),
				PromotionMaxLimit: decimal.NewFromInt(currencyInfo.PromotionMaxLimit),
			})
		}
		conditionList = append(conditionList, model.FirstDepositPromotionCondition{
			PromotionPercent:                     decimal.NewFromInt32(condition.PromotionPercent),
			CashRequireAmountFlowMultiplier:      decimal.NewFromInt32(condition.CashRequireAmountFlowMultiplier),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               conditionCurrencies,
		})
	}

	m := &model.FirstDepositPromotion{
		Promotion:                          prom,
		FirstDepositPromotionConditionList: conditionList,
		DepositConfigIdList:                in.DepositConfigIdList,
		CreatorId:                          in.CreatorId,
		Extra:                              datatypes.NewJSONType(model.FirstDepositPromotionExtra{LimitAmountFlow: in.LimitAmountFlow}),
	}

	err := l.svcCtx.Dao.FirstDepositPromotionDao().Create(l.ctx, m)
	if err != nil {
		l.Errorf("create first deposit promotion err: %+v", err)
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(m, in.Promotion.CompanyId)

	return &promotion.CreateFirstDepositPromotionResponse{BaseResp: successResp(), FirstDepositPromotion: dto.FirstDepositPromotionDto(m)}, nil
}

func (l *CreateFirstDepositPromotionLogic) RecordOperationLog(updated *model.FirstDepositPromotion, targetUserId int64) error {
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
		ActionContent:     "新增活动/首存送",
		OriginJson:        nil,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.CreateFirstDepositPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

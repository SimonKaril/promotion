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
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateLuckyWheelPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateLuckyWheelPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateLuckyWheelPromotionLogic {
	return &UpdateLuckyWheelPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateLuckyWheelPromotionLogic) UpdateLuckyWheelPromotion(in *promotion.UpdateLuckyWheelPromotionRequest) (*promotion.UpdateLuckyWheelPromotionResponse, error) {
	if in.Id <= 0 {
		return &promotion.UpdateLuckyWheelPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}
	wheelPromo, err := l.svcCtx.Dao.LuckyWheelPromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		return &promotion.UpdateLuckyWheelPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if resp := l.validatePromotionRequest(in, wheelPromo); resp != nil {
		return &promotion.UpdateLuckyWheelPromotionResponse{BaseResp: resp}, nil
	}

	// 获取condition的upsert和delete情况
	upsertConditions, deleteConditions, deleteCondCurrencies := l.getConditionUpdateDetails(in.LuckyWheelPromotionConditionList, wheelPromo)

	// 获取prize的upsert和delete情况
	upsertPrizes, deletePrizes := l.getPrizeUpdateDetails(in.LuckyWheelPromotionPrizeList, wheelPromo)
	upsertGameTypes, deleteGameTypes := l.getGameTypeUpdateDetails(in, wheelPromo)

	jsonData, _ := json.Marshal(in.Promotion.DailyPromotionLimit)
	promo := model.Promotion{
		Id:                  wheelPromo.PromotionId,
		Key:                 int32(promotion.PromotionType_PromotionTypeLuckyWheel),
		CompanyId:           in.Promotion.CompanyId,
		EventStart:          in.Promotion.EventStart,
		EventEnd:            in.Promotion.EventEnd,
		MemberCreateStart:   in.Promotion.MemberCreateStart,
		MemberCreateEnd:     in.Promotion.MemberCreateEnd,
		CurrencyCode:        in.Promotion.CurrencyCode,
		TypeList:            in.Promotion.TypeList,
		BankTypeList:        in.Promotion.BankTypeList,
		Sort:                in.Promotion.Sort,
		Mode:                promotion.PromotionMode_PromotionModeCash,
		Join:                in.Promotion.Join,
		AutoLottery:         in.Promotion.AutoLottery,
		DailyPromotionLimit: jsonData,
		GameTypeList:        upsertGameTypes,
		Extra:               datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
	}
	update := &model.LuckyWheelPromotion{
		Id:                      wheelPromo.Id,
		PromotionId:             wheelPromo.PromotionId,
		UpdaterId:               in.UpdaterId,
		Promotion:               promo,
		LuckyWheelPrizeList:     upsertPrizes,
		LuckyWheelConditionList: upsertConditions,
		Extra: datatypes.NewJSONType(model.LuckyWheelPromotionExtra{
			DrawEndTime: in.DrawEndTime,
		}),
	}

	args := &db.BulkUpdateLuckyWheelArgs{
		Promotion:                 update,
		DeleteConditions:          deleteConditions,
		DeletePrizes:              deletePrizes,
		DeleteConditionCurrencies: deleteCondCurrencies,
		DeleteGameTypes:           deleteGameTypes,
	}

	err = l.svcCtx.Dao.LuckyWheelPromotionDao().BulkUpdates(l.ctx, args)
	if err != nil {
		return &promotion.UpdateLuckyWheelPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	promotionGameTypeSync(l.ctx, l.svcCtx.Kafka, promo)
	// 记录操作日志
	go l.RecordOperationLog(wheelPromo, update, in.Promotion.CompanyId)

	return &promotion.UpdateLuckyWheelPromotionResponse{BaseResp: successResp(), LuckyWheelPromotion: dto.LuckyWheelPromotionDto(update)}, nil
}

func (l *UpdateLuckyWheelPromotionLogic) getConditionUpdateDetails(in []*promotion.LuckyWheelPromotionConditionUpdate, promo *model.LuckyWheelPromotion) ([]model.LuckyWheelCondition, []model.LuckyWheelCondition, []model.LuckyWheelConditionCurrency) {
	prevConditionMap := make(map[int64]model.LuckyWheelCondition)
	prevCondCurrencyMap := make(map[int64]model.LuckyWheelConditionCurrency)
	for _, c := range promo.LuckyWheelConditionList {
		prevConditionMap[c.Id] = c
		for _, cc := range c.CurrencyAmountInfo {
			prevCondCurrencyMap[cc.Id] = cc
		}
	}
	upsertConditions := make([]model.LuckyWheelCondition, 0)
	deleteConditions := make([]model.LuckyWheelCondition, 0)
	deleteCondCurrencies := make([]model.LuckyWheelConditionCurrency, 0)
	for _, c := range in {
		condCurrencies := make([]model.LuckyWheelConditionCurrency, 0, len(c.LuckyWheelPromotionConditionCurrency))
		for _, cc := range c.LuckyWheelPromotionConditionCurrency {
			condCurrency := model.LuckyWheelConditionCurrency{
				Id:                     cc.Id,
				ConditionId:            c.Id,
				Currency:               c.Currency,
				AmountRequire:          decimal.NewFromInt(cc.AmountRequire),
				TotalAmountRequire:     decimal.NewFromInt(cc.TotalAmountRequire),
				TotalFlowAmountRequire: decimal.NewFromInt(cc.TotalFlowAmountRequire),
				PromotionStable:        decimal.NewFromInt(cc.PromotionStable),
			}
			condCurrencies = append(condCurrencies, condCurrency)
			delete(prevCondCurrencyMap, cc.Id)
		}
		upsertConditions = append(upsertConditions, model.LuckyWheelCondition{
			Id:                 c.Id,
			PromotionReferId:   promo.Id,
			CurrencyAmountInfo: condCurrencies,
			Extra: datatypes.NewJSONType(model.LuckyWheelConditionExtra{
				Currency:          c.Currency,
				LimitedAward:      c.LimitedAward,
				DailyTimesLimit:   c.DailyTimesLimit,
				WeeklyTimesLimit:  c.WeeklyTimesLimit,
				MonthlyTimesLimit: c.MonthlyTimesLimit,
			}),
		})

		if cond, ok := prevConditionMap[c.Id]; ok {
			delete(prevConditionMap, cond.Id)
		}
	}

	for _, c := range prevConditionMap {
		deleteConditions = append(deleteConditions, c)
	}
	for _, cc := range prevCondCurrencyMap {
		deleteCondCurrencies = append(deleteCondCurrencies, cc)
	}

	return upsertConditions, deleteConditions, deleteCondCurrencies
}

func (l *UpdateLuckyWheelPromotionLogic) getPrizeUpdateDetails(in []*promotion.LuckyWheelPromotionPrizeUpdate, promo *model.LuckyWheelPromotion) ([]model.LuckyWheelPrize, []model.LuckyWheelPrize) {
	prevPrizeMap := make(map[int64]model.LuckyWheelPrize)
	for _, p := range promo.LuckyWheelPrizeList {
		prevPrizeMap[p.Id] = p
	}
	upsertPrizes := make([]model.LuckyWheelPrize, 0)
	deletePrizes := make([]model.LuckyWheelPrize, 0)
	for _, p := range in {
		// 新的奖励，已发放奖励为0
		// 更新奖励，已发放奖励为之前的已发放奖励
		var amountAwarded int64
		var timesAwarded int32
		if prize, ok := prevPrizeMap[p.Id]; ok {
			amountAwarded = prize.AmountAwarded
			timesAwarded = prize.Extra.Data().TimesAwarded
			delete(prevPrizeMap, prize.Id)
		}
		upsertPrizes = append(upsertPrizes, model.LuckyWheelPrize{
			Id:                                   p.Id,
			PromotionReferId:                     promo.Id,
			Bonus:                                p.Amount,
			AmountLimit:                          p.AmountLimit,
			Extra:                                datatypes.NewJSONType(model.LuckyWheelPrizeExtra{TimesLimit: p.TimesLimit, TimesAwarded: timesAwarded}),
			Currency:                             p.Currency,
			AmountAwarded:                        amountAwarded,
			Probability:                          p.Probability,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(p.PromotionRequireAmountFlowMultiplier),
			AwardedResetPeriod:                   p.AwardedResetPeriod,
		})

	}

	for _, p := range prevPrizeMap {
		deletePrizes = append(deletePrizes, p)
	}

	return upsertPrizes, deletePrizes
}

func (l *UpdateLuckyWheelPromotionLogic) validatePromotionRequest(in *promotion.UpdateLuckyWheelPromotionRequest, promo *model.LuckyWheelPromotion) *promotion.BaseResponse {
	if promo.Promotion.Key != int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &promo.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime

	if resp := l.validateLuckyWheelConditions(in.LuckyWheelPromotionConditionList); resp != nil {
		return resp
	}

	if resp := l.validateLuckyWheelPrizes(in.LuckyWheelPromotionPrizeList); resp != nil {
		return resp
	}

	if res := checkPromotionValid(in.LuckyWheelPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeLuckyWheel); res != nil {
		return res
	}

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeIsInvalid, svcErr.ErrorMemberTimeIsInvalid)
	}

	if in.Promotion.MemberCreateStart >= in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeAfterEventTime, svcErr.ErrorMemberTimeAfterEventTime)
	}
	proms, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx,
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.PromotionCompanyScope(in.Promotion.CompanyId))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}

	for _, p := range proms {
		if p.Id == in.Promotion.Id {
			continue
		}
		luckyWheelProm, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, p.Id)
		if err != nil {
			l.Errorf("get lucky wheel promotion by promotion id %d error: %+v", p.Id, err)
			return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		}
		// 已存在活动的有效结束时间，旧数据没有DrawEndTime字段
		endTime := luckyWheelProm.Promotion.EventEnd
		if luckyWheelProm.Extra.Data().DrawEndTime != 0 {
			endTime = luckyWheelProm.Extra.Data().DrawEndTime
		}

		// 检查新活动的时间是否与已存在的活动冲突
		if luckyWheelProm.Promotion.EventStart <= endTime && luckyWheelProm.Promotion.EventEnd >= in.Promotion.EventStart {
			return packageBaseResponse(svcErr.SvcErrorPromotionConflict, svcErr.SvcErrorPromotionConflictTxt)
		}
	}

	return nil
}

func (l *UpdateLuckyWheelPromotionLogic) validateLuckyWheelConditions(in []*promotion.LuckyWheelPromotionConditionUpdate) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	for _, c := range in {
		for _, cc := range c.LuckyWheelPromotionConditionCurrency {
			// 抽奖次数至少为1
			if cc.PromotionStable < MinLuckyWheelConditionTimesLimit {
				return packageBaseResponse(svcErr.SvcErrorPromotionLotteryTimesMustBeGreaterThanOne, svcErr.ErrorPromotionLotteryTimesMustBeGreaterThanOne)
			}
		}
	}

	return nil
}

func (l *UpdateLuckyWheelPromotionLogic) validateLuckyWheelPrizes(in []*promotion.LuckyWheelPromotionPrizeUpdate) *promotion.BaseResponse {
	currencyToPrice := make(map[string][]*promotion.LuckyWheelPromotionPrizeUpdate)
	for _, cc := range in {
		currencyToPrice[cc.Currency] = append(currencyToPrice[cc.Currency], cc)
	}
	for _, prizeList := range currencyToPrice {
		if len(prizeList) < MinNumberOfLuckyWheelPrize || len(prizeList) > MaxNumberOfLuckyWheelPrize {
			return packageBaseResponse(svcErr.SvcErrorLuckyWheelRequirePrizeListCount, svcErr.ErrorLuckyWheelRequirePrizeListCount)
		}

		var totalProbability int32
		for _, p := range prizeList {
			if p.Probability <= 0 || p.Probability > promEnum.SumLuckyWheelPrizeProbability {
				return packageBaseResponse(svcErr.SvcErrorLuckyWheelRequireProbability, svcErr.ErrorLuckyWheelRequireProbability)
			}
			if p.AmountLimit < 0 || p.Amount <= 0 {
				return packageBaseResponse(svcErr.SvcErrorLuckyWheelRequireAmount, svcErr.ErrorLuckyWheelRequireAmount)
			}
			totalProbability += p.Probability
		}

		if totalProbability != promEnum.SumLuckyWheelPrizeProbability {
			return packageBaseResponse(svcErr.SvcErrorLuckyWheelRequireProbability, svcErr.ErrorLuckyWheelRequireProbability)
		}
	}

	return nil
}

func (l *UpdateLuckyWheelPromotionLogic) getGameTypeUpdateDetails(in *promotion.UpdateLuckyWheelPromotionRequest, promo *model.LuckyWheelPromotion) ([]model.GameType, []model.GameType) {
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
			CategoryKey: g.CategoryKey,
			GameTypeKey: g.GameTypeKey,
		})

		delete(prevGameTypeMap, g.Id)
	}
	for _, g := range prevGameTypeMap {
		deleteGameTypes = append(deleteGameTypes, g)
	}
	return upsertGameTypes, deleteGameTypes
}

func (l *UpdateLuckyWheelPromotionLogic) RecordOperationLog(original *model.LuckyWheelPromotion, updated *model.LuckyWheelPromotion, targetUserId int64) error {
	originJson, _ := json.Marshal(original)
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_UPDATE),
		ActionContent:   "更新活动/转盘活动",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdateLuckyWheelPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

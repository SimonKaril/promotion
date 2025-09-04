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
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/promEnum"
	"github.com/shopspring/decimal"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	MinLuckyWheelConditionTimesLimit = 1
	MinNumberOfLuckyWheelPrize       = 3
	MaxNumberOfLuckyWheelPrize       = 8
)

type CreateLuckyWheelPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateLuckyWheelPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateLuckyWheelPromotionLogic {
	return &CreateLuckyWheelPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateLuckyWheelPromotionLogic) CreateLuckyWheelPromotion(in *promotion.CreateLuckyWheelPromotionRequest) (*promotion.CreateLuckyWheelPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateLuckyWheelPromotionResponse{BaseResp: resp}, nil
	}

	jsonData, _ := json.Marshal(in.Promotion.DailyPromotionLimit)
	prom := model.Promotion{
		CompanyId:           in.Promotion.CompanyId,
		Key:                 int32(promotion.PromotionType_PromotionTypeLuckyWheel),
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
		GameTypeList:        make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Extra:               datatypes.NewJSONType(dto.LocalizedContentsDto(in.Promotion.LocalizedContents)),
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			CategoryKey: v.CategoryKey,
			GameTypeKey: v.GameTypeKey,
		})
	}
	luckyWheelConditionList := make([]model.LuckyWheelCondition, 0, len(in.LuckyWheelPromotionConditionList))
	for _, c := range in.LuckyWheelPromotionConditionList {
		luckyWheelConditionCurrencyList := make([]model.LuckyWheelConditionCurrency, 0, len(c.LuckyWheelPromotionConditionCurrency))
		for _, cc := range c.LuckyWheelPromotionConditionCurrency {
			luckyWheelConditionCurrencyList = append(luckyWheelConditionCurrencyList, model.LuckyWheelConditionCurrency{
				Currency:               c.Currency,
				AmountRequire:          decimal.NewFromInt(cc.AmountRequire),
				TotalAmountRequire:     decimal.NewFromInt(cc.TotalAmountRequire),
				TotalFlowAmountRequire: decimal.NewFromInt(cc.TotalFlowAmountRequire),
				PromotionStable:        decimal.NewFromInt(cc.PromotionStable),
			})
		}
		luckyWheelConditionList = append(luckyWheelConditionList, model.LuckyWheelCondition{
			CurrencyAmountInfo: luckyWheelConditionCurrencyList,
			Extra: datatypes.NewJSONType(model.LuckyWheelConditionExtra{
				Currency:          c.Currency,
				LimitedAward:      c.LimitedAward,
				DailyTimesLimit:   c.DailyTimesLimit,
				WeeklyTimesLimit:  c.WeeklyTimesLimit,
				MonthlyTimesLimit: c.MonthlyTimesLimit,
			}),
		})
	}

	luckyWheelPrizeList := make([]model.LuckyWheelPrize, 0, len(in.LuckyWheelPromotionPrizeList))
	for _, p := range in.LuckyWheelPromotionPrizeList {
		luckyWheelPrizeList = append(luckyWheelPrizeList, model.LuckyWheelPrize{
			Currency:                             p.Currency,
			Bonus:                                p.Amount,
			AmountLimit:                          p.AmountLimit,
			Extra:                                datatypes.NewJSONType(model.LuckyWheelPrizeExtra{TimesLimit: p.TimesLimit, TimesAwarded: 0}),
			Probability:                          p.Probability,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(p.PromotionRequireAmountFlowMultiplier),
			AwardedResetPeriod:                   p.AwardedResetPeriod,
		})
	}

	m := model.LuckyWheelPromotion{
		Promotion:               prom,
		LuckyWheelConditionList: luckyWheelConditionList,
		LuckyWheelPrizeList:     luckyWheelPrizeList,
		Extra: datatypes.NewJSONType(model.LuckyWheelPromotionExtra{
			DrawEndTime: in.DrawEndTime,
		}),
		CreatorId: in.CreatorId,
	}

	created, err := l.svcCtx.Dao.LuckyWheelPromotionDao().Create(l.ctx, &m)
	if err != nil {
		l.Errorf("create lucky wheel promotion err: %+v", err)
		return &promotion.CreateLuckyWheelPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(&m, in.Promotion.CompanyId)

	return &promotion.CreateLuckyWheelPromotionResponse{BaseResp: successResp(), LuckyWheelPromotion: dto.LuckyWheelPromotionDto(created)}, nil
}

func (l *CreateLuckyWheelPromotionLogic) validatePromotionRequest(in *promotion.CreateLuckyWheelPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)
	}

	if in.DrawEndTime != 0 && in.DrawEndTime < in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)
	}

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeIsInvalid, svcErr.ErrorMemberTimeIsInvalid)
	}

	if in.Promotion.MemberCreateStart >= in.Promotion.EventEnd {
		return packageBaseResponse(svcErr.SvcErrorMemberTimeAfterEventTime, svcErr.ErrorMemberTimeAfterEventTime)
	}

	if resp := l.validateLuckyWheelConditions(in.LuckyWheelPromotionConditionList); resp != nil {
		return resp
	}

	if resp := l.validateLuckyWheelPrizes(in.LuckyWheelPromotionPrizeList); resp != nil {
		return resp
	}

	if res := checkPromotionValid(in.LuckyWheelPromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeLuckyWheel); res != nil {
		return res
	}

	proms, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx,
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.PromotionCompanyScope(in.Promotion.CompanyId))
	if err != nil {
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}

	for _, p := range proms {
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

func (l *CreateLuckyWheelPromotionLogic) validateLuckyWheelConditions(in []*promotion.LuckyWheelPromotionConditionCreate) *promotion.BaseResponse {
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

func (l *CreateLuckyWheelPromotionLogic) validateLuckyWheelPrizes(in []*promotion.LuckyWheelPromotionPrizeCreate) *promotion.BaseResponse {
	currencyToPrice := make(map[string][]*promotion.LuckyWheelPromotionPrizeCreate)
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

func (l *CreateLuckyWheelPromotionLogic) RecordOperationLog(updated *model.LuckyWheelPromotion, targetUserId int64) error {
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	_, udt, _ := instrument.FetchModelDiff(nil, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:             l.ctx,
		Bk:              l.svcCtx.Kafka,
		FirstModule:     int32(opsLog.FirstModule_OPERATION),
		SecondModule:    "活动设置",
		ActionType:      int32(opsLog.ActionType_ADD),
		ActionContent:   "新增活动/转盘活动",
		OriginJson:      nil,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.CreateLuckyWheelPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

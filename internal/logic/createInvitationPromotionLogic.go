package logic

import (
	"context"
	"encoding/json"
	"sort"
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

type CreateInvitationPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *CreateInvitationPromotionLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *CreateInvitationPromotionLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewCreateInvitationPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateInvitationPromotionLogic {
	return &CreateInvitationPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateInvitationPromotionLogic) CreateInvitationPromotion(in *promotion.CreateInvitationPromotionRequest) (*promotion.CreateInvitationPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateInvitationPromotionResponse{
			BaseResp: resp,
		}, nil
	}

	prom := model.Promotion{
		CompanyId:    in.Promotion.CompanyId,
		Key:          int32(promotion.PromotionType_PromotionTypeInvite),
		EventStart:   in.Promotion.EventStart,
		EventEnd:     in.Promotion.EventEnd,
		CurrencyCode: in.Promotion.CurrencyCode,
		TypeList:     in.Promotion.TypeList,
		Sort:         in.Promotion.Sort,
		ImageLink:    in.Promotion.ImageLink,
		Description:  in.Promotion.Description,
		Title:        in.Promotion.Title,
		GameTypeList: make([]model.GameType, 0, len(in.Promotion.GameTypes)),
		Mode:         in.Promotion.Mode,
		Join:         in.Promotion.Join,
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Type:    v.Type,
			SubType: v.SubType,
		})
	}

	invitePromotionConditionList := make([]model.InvitePromotionCondition, 0, len(in.InvitePromotionConditionList))
	for _, condition := range in.InvitePromotionConditionList {
		conditionCurrencies := make([]model.InviteConditionCurrency, 0, len(condition.InvitePromotionConditionCurrencyList))
		for _, currencyInfo := range condition.InvitePromotionConditionCurrencyList {
			conditionCurrencies = append(conditionCurrencies, model.InviteConditionCurrency{
				Currency:               currencyInfo.Currency,
				DepositAmountThreshold: decimal.NewFromInt(currencyInfo.DepositAmountThreshold),
				BetAmountThreshold:     decimal.NewFromInt(currencyInfo.BetAmountThreshold),
				RewardAmountPerInvitee: decimal.NewFromInt(currencyInfo.RewardAmountPerInvitee),
			})
		}
		invitePromotionConditionList = append(invitePromotionConditionList, model.InvitePromotionCondition{
			MinInvitees:                          condition.MinInvitees,
			MaxInvitees:                          condition.MaxInvitees,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               conditionCurrencies,
		})
	}

	inviteePromotionConditionCurrencies := make([]model.InvitePromotionCustomCurrency, 0, len(in.InvitePromotionCustom.InvitePromotionCustomCurrencyList))
	for _, currencyInfo := range in.InvitePromotionCustom.InvitePromotionCustomCurrencyList {
		inviteePromotionConditionCurrencies = append(inviteePromotionConditionCurrencies, model.InvitePromotionCustomCurrency{
			Currency:               currencyInfo.Currency,
			DepositAmountThreshold: decimal.NewFromInt(currencyInfo.DepositThreshold),
			BetAmountThreshold:     decimal.NewFromInt(currencyInfo.BetThreshold),
			RewardAmount:           decimal.NewFromInt(currencyInfo.RewardAmount),
		})
	}

	m := &model.InvitePromotion{
		Promotion:                        prom,
		InvitationPromotionConditionList: invitePromotionConditionList,
		InvitePromotionCustom: model.InvitePromotionCustom{
			ApplicableUserTypes:  in.InvitePromotionCustom.ApplicableUserTypes,
			IsInviteePromotionOn: in.InvitePromotionCustom.IsInviteePromotionOn,
			InviteePromotionCondition: model.InviteePromotionCondition{
				DateRangeLimit:                       in.InvitePromotionCustom.DateRangeLimit,
				PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(in.InvitePromotionCustom.PromotionRequireAmountFlowMultiplier),
				CurrencyAmountInfoList:               inviteePromotionConditionCurrencies,
			},
		},
		CreatorId: in.CreatorId,
	}

	created, err := l.svcCtx.Dao.UserInvitePromotionDao().Create(l.ctx, m)
	if err != nil {
		l.Errorf("create invite promotion err: %+v", err)
		return &promotion.CreateInvitationPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	go l.RecordOperationLog(m, in.Promotion.CompanyId)

	return &promotion.CreateInvitationPromotionResponse{BaseResp: successResp(), InvitationPromotion: dto.InvitePromotionDto(created)}, nil
}

func (l *CreateInvitationPromotionLogic) validatePromotionRequest(in *promotion.CreateInvitationPromotionRequest) *promotion.BaseResponse {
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

	if len(in.InvitePromotionCustom.InvitePromotionCustomCurrencyList) != len(in.Promotion.CurrencyCode) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if resp := l.validatePromotionCustom(in.InvitePromotionCustom, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	sort.Slice(in.InvitePromotionConditionList, func(i, j int) bool {
		return in.InvitePromotionConditionList[i].MinInvitees < in.InvitePromotionConditionList[j].MinInvitees
	})

	if resp := l.validatePromoteConditions(in.InvitePromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	if ok, err := isPromotionValid(in.InvitePromotionConditionList, in.Promotion, promotion.PromotionType_PromotionTypeInvite); !ok && err == nil {
		l.Errorf("isPromotionValid error:%v", err)
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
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

func (l *CreateInvitationPromotionLogic) validatePromotionCustom(in *promotion.InvitePromotionCustomCreate, currencies []string) *promotion.BaseResponse {
	if len(in.InvitePromotionCustomCurrencyList) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	currencyInfoMap := make(map[string]*promotion.InvitePromotionCustomCurrencyCreate)
	for _, info := range in.InvitePromotionCustomCurrencyList {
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
	return nil
}

func (l *CreateInvitationPromotionLogic) validatePromoteConditions(in []*promotion.InvitePromotionConditionCreate, currencies []string) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	prevCurrencyInfoMap := make(map[string]*promotion.InvitePromotionConditionCurrencyCreate)
	for _, info := range in[0].InvitePromotionConditionCurrencyList {
		// 禁止同一种货币重复配置
		if _, ok := prevCurrencyInfoMap[info.Currency]; ok {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
		prevCurrencyInfoMap[info.Currency] = info
	}
	// 判断货币信息是否完整
	if len(prevCurrencyInfoMap) != len(currencies) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	// 先对第一个条件的所有货币信息进行判断
	minInvitees, maxInvitees := in[0].MinInvitees, in[0].MaxInvitees
	if minInvitees > maxInvitees {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	// 对第一个条件中第一个货币信息进行判断
	for i := 1; i < len(in); i++ {
		if in[i].MinInvitees != maxInvitees+1 {
			// 被邀请人数必须连续且不重叠
			return packageBaseResponse(svcErr.SvcErrorPromotionConditionConflict, svcErr.ErrorPromotionConditionConflictTxt)
		}
		currentCurrencyInfoMap := make(map[string]*promotion.InvitePromotionConditionCurrencyCreate)
		for _, info := range in[i].InvitePromotionConditionCurrencyList {
			// 禁止同一种货币重复配置
			if _, ok := currentCurrencyInfoMap[info.Currency]; ok {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			}
			currentCurrencyInfoMap[info.Currency] = info
		}
		// 判断货币信息是否完整
		if len(currentCurrencyInfoMap) != len(currencies) {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
		for currency, info := range currentCurrencyInfoMap {
			if info.DepositAmountThreshold < prevCurrencyInfoMap[currency].DepositAmountThreshold ||
				info.BetAmountThreshold < prevCurrencyInfoMap[currency].BetAmountThreshold {
				return packageBaseResponse(svcErr.SvcErrorPromotionConditionConflict, svcErr.ErrorPromotionConditionConflictTxt)
			}
		}

		minInvitees, maxInvitees, prevCurrencyInfoMap = in[i].MinInvitees, in[i].MaxInvitees, currentCurrencyInfoMap
		if minInvitees > maxInvitees {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
	}
	return nil
}

func (l *CreateInvitationPromotionLogic) RecordOperationLog(updated *model.InvitePromotion, targetUserId int64) error {
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	_, udt, _ := fetchModelDiff(nil, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "活动设置",
		ActionType:        int32(opsLog.ActionType_ADD),
		ActionContent:     "新增活动/推荐好友",
		OriginJson:        nil,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.CreateInvitationPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

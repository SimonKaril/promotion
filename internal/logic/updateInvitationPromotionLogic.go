package logic

import (
	"context"
	"encoding/json"
	"sort"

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

type UpdateInvitationPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateInvitationPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateInvitationPromotionLogic {
	return &UpdateInvitationPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateInvitationPromotionLogic) UpdateInvitationPromotion(in *promotion.UpdateInvitationPromotionRequest) (*promotion.UpdateInvitationPromotionResponse, error) {
	// 未提供promotionReferId，无法更新
	if in.Id <= 0 {
		logx.Errorf("promotion id empty. update(%+v)", in)
		return &promotion.UpdateInvitationPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}
	invitePromo, err := l.svcCtx.Dao.UserInvitePromotionDao().Get(l.ctx, in.Id)
	if err != nil {
		return &promotion.UpdateInvitationPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if resp := l.validatePromotionRequest(in, invitePromo); resp != nil {
		return &promotion.UpdateInvitationPromotionResponse{BaseResp: resp}, nil
	}

	// 增改的InvitePromotionCustomCurrency， 要删除的InvitePromotionCustomCurrency
	upsertCustomCurrencies, deleteCustomCurrencies := l.getCustomCurrencyAmountUpdateDetails(in, invitePromo)

	promoCustom := model.InvitePromotionCustom{
		Id:                   invitePromo.InvitePromotionCustom.Id,
		ApplicableUserTypes:  in.InvitePromotionCustom.ApplicableUserTypes,
		IsInviteePromotionOn: in.InvitePromotionCustom.IsInviteePromotionOn,
		InviteePromotionCondition: model.InviteePromotionCondition{
			DateRangeLimit:                       in.InvitePromotionCustom.DateRangeLimit,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(in.InvitePromotionCustom.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               upsertCustomCurrencies,
		},
	}

	// 更新InvitePromotionCondition
	upsertConditions, deleteConditions, deleteCondCurrencies := l.getConditionUpdateDetails(in, invitePromo)

	upsertGameTypes, deleteGameTypes := l.getGameTypeUpdateDetails(in, invitePromo)

	prom := model.Promotion{
		Id:                invitePromo.PromotionId,
		Key:               int32(promotion.PromotionType_PromotionTypeInvite),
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
		GameTypeList:      upsertGameTypes,
		Mode:              in.Promotion.Mode,
		JoinType:          in.Promotion.JoinType,
	}
	update := &model.InvitePromotion{
		Id:                               invitePromo.Id,
		PromotionId:                      invitePromo.PromotionId,
		UpdaterId:                        in.UpdaterId,
		Promotion:                        prom,
		InvitePromotionCustom:            promoCustom,
		InvitationPromotionConditionList: upsertConditions,
	}

	updateArgs := &db.BulkUpdateInviteArgs{
		Promotion:                 update,
		DeleteCustomCurrencies:    deleteCustomCurrencies,
		DeleteConditions:          deleteConditions,
		DeleteConditionCurrencies: deleteCondCurrencies,
		DeleteGameTypes:           deleteGameTypes,
	}
	err = l.svcCtx.Dao.UserInvitePromotionDao().BulkUpdates(l.ctx, updateArgs)
	if err != nil {
		return &promotion.UpdateInvitationPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	go l.RecordOperationLog(invitePromo, update, in.Promotion.CompanyId)

	return &promotion.UpdateInvitationPromotionResponse{BaseResp: successResp(), InvitationPromotion: dto.InvitePromotionDto(updateArgs.Promotion)}, nil
}

func (l *UpdateInvitationPromotionLogic) getConditionUpdateDetails(in *promotion.UpdateInvitationPromotionRequest, promo *model.InvitePromotion) ([]model.InvitePromotionCondition, []model.InvitePromotionCondition, []model.InviteConditionCurrency) {
	prevConditionMap := make(map[int64]model.InvitePromotionCondition)
	for _, cond := range promo.InvitationPromotionConditionList {
		prevConditionMap[cond.Id] = cond
	}
	//要增改的条件
	upsertConditions := make([]model.InvitePromotionCondition, 0)
	//要删除的条件
	deleteConditions := make([]model.InvitePromotionCondition, 0)
	// 要删除的所有条件货币信息
	deleteCondCurrencies := make([]model.InviteConditionCurrency, 0)
	for _, cond := range in.InvitePromotionConditionList {
		prevCondCurrencyMap := make(map[int64]model.InviteConditionCurrency)
		if prevCondition, ok := prevConditionMap[cond.Id]; ok { // 条件id存在之前的conditionList中，说明是更新该条件。 cond.Id只有0(ok: false），或者之前id(ok: true)
			for _, currencyInfo := range prevCondition.CurrencyAmountInfoList { // 遍历该条件的货币信息
				prevCondCurrencyMap[currencyInfo.Id] = currencyInfo // 保存之前的货币信息， key为货币信息id. 用于后续判断是否删除
			}
			delete(prevConditionMap, prevCondition.Id) // 需要更新的条件已经记录完毕，删除
		}
		// 保存要增改的条件货币信息
		upsertCondCurrencies := make([]model.InviteConditionCurrency, 0)

		for _, currencyInfo := range cond.InvitePromotionConditionCurrencyList {
			upsertCondCurrencies = append(upsertCondCurrencies, model.InviteConditionCurrency{
				Id:                         currencyInfo.Id,
				InvitePromotionConditionId: cond.Id,
				Currency:                   currencyInfo.Currency,
				DepositAmountThreshold:     decimal.NewFromInt(currencyInfo.DepositAmountThreshold),
				BetAmountThreshold:         decimal.NewFromInt(currencyInfo.BetAmountThreshold),
				RewardAmountPerInvitee:     decimal.NewFromInt(currencyInfo.RewardAmountPerInvitee),
			})
			if _, ok := prevCondCurrencyMap[currencyInfo.Id]; ok {
				delete(prevCondCurrencyMap, currencyInfo.Id)
			}
		}
		// 剩下的删除
		for _, currencyInfo := range prevCondCurrencyMap {
			deleteCondCurrencies = append(deleteCondCurrencies, currencyInfo)
		}
		upsertConditions = append(upsertConditions, model.InvitePromotionCondition{
			Id:                                   cond.Id,
			PromotionReferId:                     promo.Id,
			MinInvitees:                          cond.MinInvitees,
			MaxInvitees:                          cond.MaxInvitees,
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(cond.PromotionRequireAmountFlowMultiplier),
			CurrencyAmountInfoList:               upsertCondCurrencies,
		})
	}

	for _, condition := range prevConditionMap {
		deleteConditions = append(deleteConditions, condition)
	}

	return upsertConditions, deleteConditions, deleteCondCurrencies
}

func (l *UpdateInvitationPromotionLogic) getCustomCurrencyAmountUpdateDetails(in *promotion.UpdateInvitationPromotionRequest, promo *model.InvitePromotion) ([]model.InvitePromotionCustomCurrency, []model.InvitePromotionCustomCurrency) {
	prevCustomCurrencyAmountInfoMap := make(map[int64]model.InvitePromotionCustomCurrency)
	for _, currencyInfo := range promo.InvitePromotionCustom.CurrencyAmountInfoList {
		prevCustomCurrencyAmountInfoMap[currencyInfo.Id] = currencyInfo
	}
	upsertCustomCurrencyInfo := make([]model.InvitePromotionCustomCurrency, 0)
	deleteCustomCurrencyInfo := make([]model.InvitePromotionCustomCurrency, 0)
	for _, currencyInfo := range in.InvitePromotionCustom.InvitePromotionCustomCurrencyList {
		// 有id的更新， 没有id的创建
		upsertCustomCurrencyInfo = append(upsertCustomCurrencyInfo, model.InvitePromotionCustomCurrency{
			Id:                      currencyInfo.Id,
			InvitePromotionCustomId: promo.InvitePromotionCustom.Id,
			Currency:                currencyInfo.Currency,
			DepositAmountThreshold:  decimal.NewFromInt(currencyInfo.DepositThreshold),
			BetAmountThreshold:      decimal.NewFromInt(currencyInfo.BetThreshold),
			RewardAmount:            decimal.NewFromInt(currencyInfo.RewardAmount),
		})

		if prevCurrencyInfo, ok := prevCustomCurrencyAmountInfoMap[currencyInfo.Id]; ok {
			delete(prevCustomCurrencyAmountInfoMap, prevCurrencyInfo.Id)
		}
	}
	// 剩下的删除
	for _, currencyInfo := range prevCustomCurrencyAmountInfoMap {
		deleteCustomCurrencyInfo = append(deleteCustomCurrencyInfo, currencyInfo)
	}
	return upsertCustomCurrencyInfo, deleteCustomCurrencyInfo
}

func (l *UpdateInvitationPromotionLogic) validatePromotionRequest(in *promotion.UpdateInvitationPromotionRequest, promo *model.InvitePromotion) *promotion.BaseResponse {
	//注册送和邀请送都必须是默认参与
	if in.Promotion.JoinType != promotion.PromotionJoinType_PromotionJoinTypeDefault {
		logx.Errorf("invitation promotion must be default involvement. update(%+v)", in)
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if promo.Promotion.Key != int32(promotion.PromotionType_PromotionTypeInvite) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	startTime, response := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, &promo.Promotion)
	if response != nil {
		return response
	}
	in.Promotion.EventStart = startTime
	if len(in.Promotion.CurrencyCode) == 0 {
		l.Logger.Infof("promotion currency empty. invite promotion(%d) update(%+v)", promo.Id, in.Promotion)
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	in.Promotion.CurrencyCode = UniqueStringSlice(in.Promotion.CurrencyCode)

	if len(in.InvitePromotionCustom.InvitePromotionCustomCurrencyList) != len(in.Promotion.CurrencyCode) {
		l.Logger.Infof("promotion custom currency and currency mismatch invite promotion(%d) update(%+v)", promo.Id, in.Promotion)
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if resp := l.validatePromoteCustom(in.InvitePromotionCustom, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	if checkPromotionIsLegal(in.InvitePromotionCustom, in.Promotion, promotion.PromotionType_PromotionTypeInvite) {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	sort.Slice(in.InvitePromotionConditionList, func(i, j int) bool {
		return in.InvitePromotionConditionList[i].MinInvitees < in.InvitePromotionConditionList[j].MinInvitees
	})

	if resp := l.validatePromoteConditions(in.InvitePromotionConditionList, in.Promotion.CurrencyCode); resp != nil {
		return resp
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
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

func (l *UpdateInvitationPromotionLogic) validatePromoteConditions(in []*promotion.InvitePromotionConditionUpdate, currencies []string) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	prevCurrencyInfoMap := make(map[string]*promotion.InvitePromotionConditionCurrencyUpdate)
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
		currentCurrencyInfoMap := make(map[string]*promotion.InvitePromotionConditionCurrencyUpdate)
		for _, info := range in[0].InvitePromotionConditionCurrencyList {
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

func (l *UpdateInvitationPromotionLogic) validatePromoteCustom(in *promotion.InvitePromotionCustomUpdate, currencies []string) *promotion.BaseResponse {
	if len(in.InvitePromotionCustomCurrencyList) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	currencyInfoMap := make(map[string]*promotion.InvitePromotionCustomCurrencyUpdate)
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

func (l *UpdateInvitationPromotionLogic) getGameTypeUpdateDetails(in *promotion.UpdateInvitationPromotionRequest, promo *model.InvitePromotion) ([]model.GameType, []model.GameType) {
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

func (l *UpdateInvitationPromotionLogic) RecordOperationLog(original *model.InvitePromotion, updated *model.InvitePromotion, targetUserId int64) error {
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
		ActionContent:   "更新活动/邀请送",
		OriginJson:      ori,
		UpdatedJson:     udt,
		CrrRpcApi:       "promotion.UpdateInvitationPromotion",
		OpsLogInfoExtra: mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

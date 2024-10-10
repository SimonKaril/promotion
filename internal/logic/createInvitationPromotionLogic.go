package logic

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqLogic"
	"sort"
	"time"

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
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Type:    v.Type,
			SubType: v.SubType,
		})
	}

	invitePromotionConditionList := make([]model.InvitePromotionCondition, 0, len(in.InvitePromotionConditionList))
	for _, condition := range in.InvitePromotionConditionList {
		invitePromotionConditionList = append(invitePromotionConditionList, model.InvitePromotionCondition{
			MinInvitees:                          condition.MinInvitees,
			MaxInvitees:                          condition.MaxInvitees,
			DepositAmountThreshold:               decimal.NewFromInt(condition.DepositAmountThreshold),
			BetAmountThreshold:                   decimal.NewFromInt(condition.BetAmountThreshold),
			RewardAmountPerInvitee:               decimal.NewFromInt(condition.RewardAmountPerInvitee),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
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
				DepositAmountThreshold:               decimal.NewFromInt(in.InvitePromotionCustom.DepositThreshold),
				BetAmountThreshold:                   decimal.NewFromInt(in.InvitePromotionCustom.BetThreshold),
				RewardAmount:                         decimal.NewFromInt(in.InvitePromotionCustom.RewardAmount),
				PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(in.InvitePromotionCustom.PromotionRequireAmountFlowMultiplier),
			},
		},
		CreatorId: in.CreatorId,
	}

	created, err := l.svcCtx.Dao.UserInvitePromotionDao().Create(l.ctx, m)
	if err != nil {
		logx.Errorf("create invite promotion err: %+v", err)
		return &promotion.CreateInvitationPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 获取创建后的活动信息
	updatedJson, _ := json.Marshal(created)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       "运营管理",
		SecondModule:      "活动设置",
		ActionType:        "新增",
		ActionContent:     "新增活动/推荐好友",
		OriginJson:        nil,
		UpdatedJson:       updatedJson,
		CrrRpcApi:         "promotion.CreateInvitationPromotion",
		DownStreamRpcApis: nil,
	}

	mqLogic.NewLogInfo(params).RecordOperationLog(in.Promotion.CompanyId)

	return &promotion.CreateInvitationPromotionResponse{BaseResp: successResp(), InvitationPromotion: dto.InvitePromotionDto(created)}, nil
}

func (l *CreateInvitationPromotionLogic) validatePromotionRequest(in *promotion.CreateInvitationPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	sort.Slice(in.InvitePromotionConditionList, func(i, j int) bool {
		return in.InvitePromotionConditionList[i].MinInvitees < in.InvitePromotionConditionList[j].MinInvitees
	})

	if resp := l.validatePromoteConditions(in.InvitePromotionConditionList); resp != nil {
		return resp
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.CurrencyCodeScope(in.Promotion.CurrencyCode),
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

func (l *CreateInvitationPromotionLogic) validatePromoteConditions(in []*promotion.InvitePromotionConditionCreate) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	minInvitees, maxInvitees, depositThreshold, betThreshold := in[0].MinInvitees, in[0].MaxInvitees, in[0].DepositAmountThreshold, in[0].BetAmountThreshold

	if minInvitees > maxInvitees {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	for i := 1; i < len(in); i++ {
		if in[i].MinInvitees != maxInvitees+1 {
			// 被邀请人数必须连续且不重叠
			return packageBaseResponse(svcErr.SvcErrorPromotionConditionConflict, svcErr.ErrorPromotionConditionConflictTxt)
		}
		if in[i].DepositAmountThreshold < depositThreshold {
			// 累计充值金额不可小于前一个
			return packageBaseResponse(svcErr.SvcErrorPromotionConditionConflict, svcErr.ErrorPromotionConditionConflictTxt)
		}
		if in[i].BetAmountThreshold < betThreshold {
			// 下注累计金额不可小于前一个
			return packageBaseResponse(svcErr.SvcErrorPromotionConditionConflict, svcErr.ErrorPromotionConditionConflictTxt)
		}

		minInvitees, maxInvitees, depositThreshold, betThreshold = in[i].MinInvitees, in[i].MaxInvitees, in[i].DepositAmountThreshold, in[i].BetAmountThreshold
		if minInvitees > maxInvitees {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
	}
	return nil
}

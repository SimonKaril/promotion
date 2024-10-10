package logic

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqLogic"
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
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.CurrencyCodeScope(in.Promotion.CurrencyCode),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeFirstDeposit)),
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

func (l *CreateFirstDepositPromotionLogic) CreateFirstDepositPromotion(in *promotion.CreateFirstDepositPromotionRequest) (*promotion.CreateFirstDepositPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: resp}, nil
	}
	prom := model.Promotion{
		Key:                 int32(promotion.PromotionType_PromotionTypeFirstDeposit),
		CompanyId:           in.Promotion.CompanyId,
		EventStart:          in.Promotion.EventStart,
		EventEnd:            in.Promotion.EventEnd,
		MemberCreateStart:   in.Promotion.MemberCreateStart,
		MemberCreateEnd:     in.Promotion.MemberCreateEnd,
		CurrencyCode:        in.Promotion.CurrencyCode,
		TypeList:            in.Promotion.TypeList,
		Sort:                in.Promotion.Sort,
		DailyPromotionLimit: in.Promotion.DailyPromotionLimit,
		ImageLink:           in.Promotion.ImageLink,
		Description:         in.Promotion.Description,
		Title:               in.Promotion.Title,
		GameTypeList:        make([]model.GameType, 0, len(in.Promotion.GameTypes)),
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Type:    v.Type,
			SubType: v.SubType,
		})
	}

	// todo: 金额和优惠时间范围都应当递增趋势
	conditionList := make([]model.FirstDepositPromotionCondition, 0, len(in.FirstDepositPromotionConditionList))
	for _, condition := range in.FirstDepositPromotionConditionList {
		conditionList = append(conditionList, model.FirstDepositPromotionCondition{
			AmountRequire:                        decimal.NewFromInt(condition.AmountRequire),
			PromotionStable:                      decimal.NewFromInt(condition.PromotionStable),
			PromotionPercent:                     decimal.NewFromInt32(condition.PromotionPercent),
			PromotionMaxLimit:                    decimal.NewFromInt(condition.PromotionMaxLimit),
			CashRequireAmountFlowMultiplier:      decimal.NewFromInt32(condition.CashRequireAmountFlowMultiplier),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
		})
	}

	m := &model.FirstDepositPromotion{
		Promotion:                          prom,
		FirstDepositPromotionConditionList: conditionList,
		DepositConfigIdList:                in.DepositConfigIdList,
		CreatorId:                          in.CreatorId,
	}

	err := l.svcCtx.Dao.FirstDepositPromotionDao().Create(l.ctx, m)
	if err != nil {
		logx.Errorf("create first deposit promotion err: %+v", err)
		return &promotion.CreateFirstDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 获取创建后的活动信息
	updatedJson, _ := json.Marshal(m)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       "运营管理",
		SecondModule:      "活动设置",
		ActionType:        "新增",
		ActionContent:     "新增活动/首存送",
		OriginJson:        nil,
		UpdatedJson:       updatedJson,
		CrrRpcApi:         "promotion.CreateFirstDepositPromotion",
		DownStreamRpcApis: nil,
	}

	mqLogic.NewLogInfo(params).RecordOperationLog(in.Promotion.CompanyId)

	return &promotion.CreateFirstDepositPromotionResponse{BaseResp: successResp(), FirstDepositPromotion: dto.FirstDepositPromotionDto(m)}, nil
}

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

type CreateDepositPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateDepositPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateDepositPromotionLogic {
	return &CreateDepositPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateDepositPromotionLogic) validatePromotionRequest(in *promotion.CreateDepositPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if in.Promotion.MemberCreateEnd <= in.Promotion.MemberCreateStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	if resp := l.validatePromoteConditions(in.DepositPromotionConditionList); resp != nil {
		return resp
	}

	count, err := l.svcCtx.Dao.PromotionDao().Count(l.ctx,
		db.PromotionEventOverlapScope(in.Promotion.EventStart, in.Promotion.EventEnd),
		db.CurrencyCodeScope(in.Promotion.CurrencyCode),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeDeposit)),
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

func (l *CreateDepositPromotionLogic) validatePromoteConditions(in []*promotion.DepositPromotionConditionCreate) *promotion.BaseResponse {
	if len(in) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	isTotalAmountRequire, isAmountRequire := in[0].TotalAmountRequire > 0, in[0].AmountRequire > 0

	if (!isTotalAmountRequire && !isAmountRequire) || isTotalAmountRequire && isAmountRequire {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	for i := 1; i < len(in); i++ {
		if isTotalAmountRequire && (in[i].TotalAmountRequire == 0 || in[i].AmountRequire > 0) {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
		if isAmountRequire && (in[i].TotalAmountRequire > 0 || in[i].AmountRequire == 0) {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		}
	}
	return nil
}

func (l *CreateDepositPromotionLogic) CreateDepositPromotion(in *promotion.CreateDepositPromotionRequest) (*promotion.CreateDepositPromotionResponse, error) {
	if resp := l.validatePromotionRequest(in); resp != nil {
		return &promotion.CreateDepositPromotionResponse{
			BaseResp: resp,
		}, nil
	}

	prom := model.Promotion{
		Key:                 int32(promotion.PromotionType_PromotionTypeDeposit),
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
		Title:               in.Promotion.Title,
		Description:         in.Promotion.Description,
		GameTypeList:        make([]model.GameType, 0, len(in.Promotion.GameTypes)),
	}

	for _, v := range in.Promotion.GameTypes {
		prom.GameTypeList = append(prom.GameTypeList, model.GameType{
			Type:    v.Type,
			SubType: v.SubType,
		})
	}

	// todo: 金额和优惠时间范围都应当递增趋势
	depositPromotionConditionList := make([]model.DepositPromotionCondition, 0, len(in.DepositPromotionConditionList))
	for _, condition := range in.DepositPromotionConditionList {
		depositPromotionConditionList = append(depositPromotionConditionList, model.DepositPromotionCondition{
			TotalAmountRequireDateRangeLimit:     condition.TotalAmountRequireDateRangeLimit,
			TotalAmountRequire:                   decimal.NewFromInt(condition.TotalAmountRequire),
			AmountRequire:                        decimal.NewFromInt(condition.AmountRequire),
			PromotionStable:                      decimal.NewFromInt(condition.PromotionStable),
			PromotionPercent:                     decimal.NewFromInt32(condition.PromotionPercent),
			PromotionMaxLimit:                    decimal.NewFromInt(condition.PromotionMaxLimit),
			CashRequireAmountFlowMultiplier:      decimal.NewFromInt32(condition.CashRequireAmountFlowMultiplier),
			PromotionRequireAmountFlowMultiplier: decimal.NewFromInt32(condition.PromotionRequireAmountFlowMultiplier),
			PromotionDateRangeLimit:              condition.PromotionDateRangeLimit,
			PromotionTimesLimit:                  condition.PromotionTimesLimit,
		})
	}

	m := &model.DepositPromotion{
		Promotion:                     prom,
		DepositPromotionConditionList: depositPromotionConditionList,
		DepositConfigIdList:           in.DepositConfigIdList,
		CreatorId:                     in.CreatorId,
	}

	err := l.svcCtx.Dao.DepositPromotionDao().Create(l.ctx, m)
	if err != nil {
		logx.Errorf("create deposit promotion err: %+v", err)
		return &promotion.CreateDepositPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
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
		ActionContent:     "新增活动/充值送",
		OriginJson:        nil,
		UpdatedJson:       updatedJson,
		CrrRpcApi:         "promotion.CreateDepositPromotion",
		DownStreamRpcApis: nil,
	}

	mqLogic.NewLogInfo(params).RecordOperationLog(in.Promotion.CompanyId)

	return &promotion.CreateDepositPromotionResponse{BaseResp: successResp(), DepositPromotion: dto.DepositPromotionDto(m)}, nil
}

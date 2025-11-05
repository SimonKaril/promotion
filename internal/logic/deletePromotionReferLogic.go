package logic

import (
	"context"
	"encoding/json"
	"errors"
	"git.168tzi.com/cash/common/trace"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeletePromotionReferLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeletePromotionReferLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePromotionReferLogic {
	return &DeletePromotionReferLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeletePromotionReferLogic) DeletePromotionRefer(in *promotion.DeletePromotionReferRequest) (*promotion.DeletePromotionReferResponse, error) {
	// 获取原始活动信息
	original, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, in.PromotionId)
	if err != nil {
		l.Logger.Errorf("DeletePromotionRefer before delete db select error! in(%+v) err(%+v)", in, err)
		return &promotion.DeletePromotionReferResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	isLuckyWheel := false
	if original.Key == int32(promotion.PromotionType_PromotionTypeLuckyWheel) {
		isLuckyWheel = true
	}
	// 删除活动
	err = l.svcCtx.Dao.PromotionReferDao().DeleteByPromotionId(l.ctx, in.PromotionId)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("delete promotion refer error: %+v", err)
		return &promotion.DeletePromotionReferResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(original, original.CompanyId)

	if isLuckyWheel {
		go l.executeAutoLottery(in.PromotionId)
	}

	return &promotion.DeletePromotionReferResponse{BaseResp: successResp()}, nil
}

func (l *DeletePromotionReferLogic) executeAutoLottery(promotionId int64) error {
	luckyWheelPromotion, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, promotionId)
	if err != nil {
		l.Logger.Errorf("get lucky wheel promotion error: %+v", err)
		return err
	}
	userResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListUserWithExtra(l.ctx, &users.ListUserWithExtraRequest{UserId: []int64{luckyWheelPromotion.Promotion.CompanyId}})
	if err != nil {
		l.Logger.Errorf("get userResp error: %+v", err)
		return err
	}
	if len(userResp.UserList) == 0 {
		l.Logger.Errorf("get userResp empty: %+v", userResp)
		return errors.New("get userResp empty")
	}
	traceId := trace.GetTraceIdFromContext(l.ctx)
	newTraceCtx := logx.ContextWithFields(context.Background(), logx.LogField{Key: "trace", Value: traceId})
	if traceId == "" {
		newTraceCtx = trace.RecreateTraceContext(context.Background(), trace.Params{})
	}
	NewAutoLottery(l.svcCtx).Execute(newTraceCtx, luckyWheelPromotion, userResp.UserList[0].CompanyExtra.Timezone)

	return nil
}

func (l *DeletePromotionReferLogic) RecordOperationLog(original *model.Promotion, targetUserId int64) error {
	originalJson, _ := json.Marshal(original)
	//PromotionTypeDeposit = 1;
	//PromotionTypeFirstDeposit = 2;
	//PromotionTypeRegister = 3;
	//PromotionTypeInvite = 4;
	//PromotionTypeLuckyWheel = 5;
	//PromotionTypeExternal = 6;
	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := instrument.FetchModelDiff(original, nil)
	actionContent := "删除活动/" + getPromotionTypeString(promotion.PromotionType(original.Key))

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "活动设置",
		ActionType:        int32(opsLog.ActionType_DELETE),
		ActionContent:     actionContent,
		OriginJson:        ori,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.DeletePromotionRefer",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: originalJson, CompleteUpdated: nil},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

func getPromotionTypeString(key promotion.PromotionType) string {
	switch key {
	case promotion.PromotionType_PromotionTypeUnknown:
		return "unknown"
	case promotion.PromotionType_PromotionTypeDeposit:
		return "充值送"
	case promotion.PromotionType_PromotionTypeFirstDeposit:
		return "首充送"
	case promotion.PromotionType_PromotionTypeRegister:
		return "注册送"
	case promotion.PromotionType_PromotionTypeInvite:
		return "推荐好友"
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		return "转盘活动"
	case promotion.PromotionType_PromotionTypeExternal:
		return "活动内容"
	case promotion.PromotionType_PromotionTypeSignIn:
		return "签到送"
	default:
		return "unknown"
	}
}

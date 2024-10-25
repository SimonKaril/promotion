package logic

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/protocol/opsLog"

	"git.168tzi.com/cash/common/svcErr"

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
	originJson, _ := json.Marshal(original)

	// 删除活动
	err = l.svcCtx.Dao.PromotionReferDao().DeleteByPromotionId(l.ctx, in.PromotionId)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("delete promotion refer error: %+v", err)
		return &promotion.DeletePromotionReferResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "活动设置",
		ActionType:        int32(opsLog.ActionType_DELETE),
		ActionContent:     "删除活动",
		OriginJson:        originJson,
		UpdatedJson:       nil,
		CrrRpcApi:         "promotion.DeletePromotionRefer",
		DownStreamRpcApis: nil,
	}

	go mqLogic.NewLogInfo(params).RecordOperationLog(original.CompanyId)

	return &promotion.DeletePromotionReferResponse{BaseResp: successResp()}, nil
}

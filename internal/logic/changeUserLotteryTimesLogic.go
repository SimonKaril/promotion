package logic

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/jinzhu/copier"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
)

type ChangeUserLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewChangeUserLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeUserLotteryTimesLogic {
	return &ChangeUserLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ChangeUserLotteryTimesLogic) ChangeUserLotteryTimes(in *promotion.ChangeUserLotteryTimesRequest) (*promotion.ChangeUserLotteryTimesResponse, error) {
	res := &promotion.ChangeUserLotteryTimesResponse{BaseResp: successResp()}
	record, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(l.ctx, nil, in.UserId, in.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	var oldRecord model.UserSpinTimesRecord
	_ = copier.Copy(&oldRecord, record)
	switch in.Operation {
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationManual:
		record.ManualGiftTimes += in.Times
		record.UsedTimes += in.Times
		record.ResidueTimes -= in.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem:
		record.SystemGiftTimes += in.Times
		record.UsedTimes += in.Times
		record.ResidueTimes -= in.Times
	}

	err = l.svcCtx.Dao.UserSpinTimesRecordDao().Save(l.ctx, record)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	detailRecord := model.UserSpinTimesDetailRecord{
		UserId:        in.UserId,
		PromotionId:   in.PromotionId,
		Currency:      in.Currency,
		Times:         in.Times,
		OperationType: int32(in.Operation),
		Extra:         datatypes.NewJSONType(model.UserSpinTimesDetailRecordExtra{Remark: in.Remark}),
	}
	err = l.svcCtx.Dao.UserSpinTimesDetailRecordDao().Save(l.ctx, &detailRecord)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Times = record.ResidueTimes
	res.UserId = in.UserId
	go l.RecordOperationLog(&oldRecord, record, in.UserId)

	return res, nil
}

func (l *ChangeUserLotteryTimesLogic) RecordOperationLog(original *model.UserSpinTimesRecord, updated *model.UserSpinTimesRecord, targetUserId int64) error {
	originalJson, _ := json.Marshal(original)
	updatedJson, _ := json.Marshal(updated)

	// 获取前后差异, 根据日志重要性, 选择是否处理error
	ori, udt, _ := fetchModelDiff(original, updated)

	// 记录操作日志
	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_USER),
		SecondModule:      "会员",
		ActionType:        int32(opsLog.ActionType_ADD),
		ActionContent:     "修改今日抽奖次数",
		OriginJson:        ori,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.ChangeUserLotteryTimes",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: originalJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

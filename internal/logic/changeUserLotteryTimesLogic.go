package logic

import (
	"context"
	"encoding/json"
	"time"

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

func (l *ChangeUserLotteryTimesLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *ChangeUserLotteryTimesLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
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

	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	record, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(l.ctx, nil, in.UserId, prom.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if record == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	var oldRecord model.UserSpinTimesRecord
	_ = copier.Copy(&oldRecord, record)
	switch in.Operation {
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationManual:
		record.ManualGiftTimes += in.Times
		record.ResidueTimes += in.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem:
		record.SystemGiftTimes += in.Times
		record.ResidueTimes += in.Times
	}
	if record.ResidueTimes <= 0 {
		record.ResidueTimes = 0
	}

	recordDao := l.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := l.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(l.ctx, []func() error{
		func() error {
			err = recordDao.Save(l.ctx, record)
			if err != nil {
				return err
			}
			return nil
		},
		func() error {
			recordDetail := model.UserSpinTimesRecordDetail{
				UserId:        in.UserId,
				PromotionId:   prom.PromotionId,
				Currency:      in.Currency,
				Times:         in.Times,
				OperationType: int32(in.Operation),
				Extra:         datatypes.NewJSONType(model.UserSpinTimesRecordDetailExtra{Remark: in.Remark}),
			}
			err = detailRecordDao.Save(l.ctx, &recordDetail)
			if err != nil {
				return err
			}
			return nil
		},
	})
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Times = record.ResidueTimes
	res.UserId = in.UserId
	go l.RecordOperationLog(&oldRecord, record, in.CompanyId)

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
		FirstModule:       int32(opsLog.FirstModule_PROMOTION),
		SecondModule:      "会员",
		ActionType:        int32(opsLog.ActionType_UPDATE),
		ActionContent:     "手动修改抽奖次数",
		OriginJson:        ori,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.ChangeUserLotteryTimes",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: originalJson, CompleteUpdated: updatedJson},
	}

	return mqLogic.NewLogInfo(params).RecordOperationLog(targetUserId)
}

package logic

import (
	"context"
	"encoding/json"
	"time"

	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/logic/promotionStatus"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"

	"github.com/zeromicro/go-zero/core/logx"
)

type QuitPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *QuitPromotionLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *QuitPromotionLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewQuitPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuitPromotionLogic {
	return &QuitPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

type contextKey string

const (
	LockedKey contextKey = "Locked"
)

func (l *QuitPromotionLogic) SetLocked(locked bool) {
	l.ctx = context.WithValue(l.ctx, LockedKey, locked)
}

func (l *QuitPromotionLogic) Locked() bool {
	if val, ok := l.ctx.Value(LockedKey).(bool); ok {
		return val
	}
	return false
}

func (l *QuitPromotionLogic) QuitPromotion(in *promotion.QuitPromotionRequest) (*promotion.QuitPromotionResponse, error) {
	res := &promotion.QuitPromotionResponse{BaseResp: successResp()}

	prom, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, in.PromotionId)
	if err != nil {
		l.Errorf("GetPromotionById(%v) error(%v)", in.PromotionId, err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	// 检查活动类型
	if prom.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		l.Errorf("This promotion's join type is default, not manual, promotionId: %d", in.PromotionId)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	if !l.Locked() {
		redisLock, err := utils.AcquireLockIfNeeded(l, l.ctx, prom, in.UserId)
		if err != nil {
			l.Errorf("try to get promotion:%d, AcquireLockIfNeeded error(%v)", in.PromotionId, err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorSystem, svcErr.ErrorSystemTxt)
			return nil, err
		}
		defer utils.Unlock(l.ctx, redisLock)
	}

	// 检查是否参与此活动并且非退出非完成
	record, err := l.svcCtx.Dao.UserJoinRecordDao().Get(l.ctx, in.UserId, db.PromotionIdScope(in.PromotionId), db.Quit(0), db.Completed(0), db.PromotionFilterScope(
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
	))

	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().List(%v) error(%v)", in, err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	if record == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	if prom.Key != int32(promotion.PromotionType_PromotionTypeLuckyWheel) { //转盘活动随时可退出，todo: 2025.04.14版本转盘活动不可主动参与，先留着备用
		//查询此活动的状态
		status, canQuit, err := promotionStatus.GetSingleManualJoinPromotionStatus(l, record, in.UserId)
		if err != nil {
			l.Errorf("getSingleManualJoinPromotionStatus failed: %+v, userId: %d, record: %d", err, in.UserId, record.Id)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorSystem, svcErr.ErrorSystemTxt)
			return res, nil
		}

		if !canQuit {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			res.Status = status
			return res, nil
		}
	}

	//更新记录
	record.QuitTime = time.Now().UnixMilli()
	err = l.svcCtx.Dao.UserJoinRecordDao().Save(l.ctx, record)
	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().Create(%v) error(%v)", in, err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		res.Status = promotion.PromotionStatus_PromotionStatusProcessing
		return res, nil
	}

	// 记录操作日志
	go l.recordOperationLog(prom.Key, in.UserId)

	return res, nil
}

func (l *QuitPromotionLogic) recordOperationLog(key int32, userId int64) error {
	origin := map[string]interface{}{"Key": key}
	originJson, _ := json.Marshal(origin)

	ori, _, _ := instrument.FetchModelDiff(origin, nil)

	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_OPERATION),
		SecondModule:      "优惠活动",
		ActionType:        int32(opsLog.ActionType_UnKnownAction),
		ActionContent:     "退出活动",
		OriginJson:        ori,
		UpdatedJson:       nil,
		CrrRpcApi:         "promotion.QuitPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: nil},
	}
	return mqLogic.NewLogInfo(params).RecordOperationLog(userId)
}

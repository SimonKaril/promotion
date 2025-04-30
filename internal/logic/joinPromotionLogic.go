package logic

import (
	"context"
	"encoding/json"
	"errors"
	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/logic/promotionStatus"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"time"
)

type JoinPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *JoinPromotionLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *JoinPromotionLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewJoinPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *JoinPromotionLogic {
	return &JoinPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *JoinPromotionLogic) JoinPromotion(in *promotion.JoinPromotionRequest) (*promotion.BaseResponse, error) {
	res := &promotion.BaseResponse{}

	prom, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, in.PromotionId)
	if err != nil {
		l.Errorf("GetPromotionById(%v) error(%v)", in.PromotionId, err)
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}
	// 检查活动类型
	if prom.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		l.Errorf("This promotion's join type is default, not manual, promotionId: %d", in.PromotionId)
		res.Code = svcErr.SvcErrorParam
		res.Message = svcErr.ErrorParamTxt
		return res, nil
	}
	// 活动有效性检查
	if prom.Disabled || prom.EventStart > time.Now().UnixMilli() || prom.EventEnd < time.Now().UnixMilli() {
		l.Errorf("can't join the prom:%v, now:%v", prom, time.Now().UnixMilli())
		res.Code = svcErr.SvcErrorNotEligibleForPromotion
		res.Message = svcErr.ErrorNotEligibleForPromotion
		return res, nil
	}

	redisLock, err := utils.AcquireLockIfNeeded(l, l.ctx, prom, in.UserId)
	if err != nil {
		l.Errorf("try to get promotion:%d, AcquireLockIfNeeded error(%v)", in.PromotionId, err)
		res.Code = svcErr.SvcErrorSystem
		res.Message = svcErr.ErrorSystemTxt
		return res, nil
	}
	defer utils.Unlock(l.ctx, redisLock)

	// 查询是否参加该活动
	record, err := l.svcCtx.Dao.UserJoinRecordDao().Get(l.ctx, in.UserId, db.PromotionIdScope(in.PromotionId))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		l.Errorf("dao.UserJoinRecordDao().List(%v) error(%v)", in, err)
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	stats, err := promotionStatus.GetUserPromotionStatuses(l, []model.Promotion{*prom}, in.UserId)
	if errors.Is(err, promotionStatus.MySqlError) {
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	} else if errors.Is(err, promotionStatus.RpcError) {
		res.Code = svcErr.SvcErrorRpcService
		res.Message = svcErr.ErrorRpcServiceTxt
		return res, nil
	}

	for _, s := range stats {
		if s.PromotionId != in.PromotionId {
			continue
		}

		if s.Status != promotion.PromotionStatus_PromotionStatusCanJoin {
			l.Errorf("can't join the prom:%v, status:%d", prom, s.Status)
			res.Code = svcErr.SvcErrorNotEligibleForPromotion
			res.Message = svcErr.ErrorNotEligibleForPromotion
			return res, nil
		}
	}

	if record.Id == 0 {
		err = l.svcCtx.Dao.UserJoinRecordDao().Create(l.ctx, in.UserId, in.PromotionId)
		if err != nil {
			l.Errorf("dao.UserJoinRecordDao().Create(%v) error(%v)", in, err)
			res.Code = svcErr.SvcErrorMysql
			res.Message = svcErr.ErrorMysqlTxt
			return res, nil
		}
	} else {
		record.QuitTime = 0
		err = l.svcCtx.Dao.UserJoinRecordDao().Save(l.ctx, record)
		if err != nil {
			l.Errorf("dao.UserJoinRecordDao().Save(%v) error(%v)", in, err)
			res.Code = svcErr.SvcErrorMysql
			res.Message = svcErr.ErrorMysqlTxt
			return res, nil
		}
	}

	// 记录操作日志
	go l.recordOperationLog(prom.Key, in.UserId)

	res.Code = svcErr.Success
	res.Message = svcErr.SuccessTxt
	return res, nil
}

func (l *JoinPromotionLogic) recordOperationLog(key int32, userId int64) error {
	updated := map[string]interface{}{"Key": key}
	updatedJson, _ := json.Marshal(updated)

	_, udt, _ := instrument.FetchModelDiff(nil, updated)

	params := &mqLogic.LogInfoParams{
		Ctx:               l.ctx,
		Bk:                l.svcCtx.Kafka,
		FirstModule:       int32(opsLog.FirstModule_PROMOTION),
		SecondModule:      "优惠活动",
		ActionType:        int32(opsLog.ActionType_UnKnownAction),
		ActionContent:     "参与活动",
		OriginJson:        nil,
		UpdatedJson:       udt,
		CrrRpcApi:         "promotion.JoinPromotion",
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: nil, CompleteUpdated: updatedJson},
	}
	return mqLogic.NewLogInfo(params).RecordOperationLog(userId)
}

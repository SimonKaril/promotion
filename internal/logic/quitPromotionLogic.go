package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/utils"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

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
	redisLock, err := utils.AcquireLockIfNeeded(l, l.ctx, prom, in.UserId)
	if err != nil {
		l.Errorf("try to get promotion:%d, AcquireLockIfNeeded error(%v)", in.PromotionId, err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorSystem, svcErr.ErrorSystemTxt)
		return nil, err
	}
	defer utils.UnlockPromotion(l.ctx, redisLock)

	// 检查是否参与此活动并且非退出非完成
	record, err := l.svcCtx.Dao.UserJoinRecordDao().Get(l.ctx, in.UserId, db.PromotionIdScope(in.PromotionId), db.NotQuit(0), db.UnCompleted(0), db.PromotionFilterScope(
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

	//查询此活动的状态
	status, canQuit, err := getSingleManualJoinPromotionStatus(l, record, in.UserId)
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

	//更新记录
	record.QuitTime = time.Now().UnixMilli()
	err = l.svcCtx.Dao.UserJoinRecordDao().Save(l.ctx, record)
	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().Create(%v) error(%v)", in, err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		res.Status = promotion.PromotionStatus_PromotionStatusProcessing
		return res, nil
	}

	return res, nil
}

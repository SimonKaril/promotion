package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"github.com/zeromicro/go-zero/core/logx"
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
		res.Code = svcErr.SvcErrorNotEligibleForPromotion
		res.Message = svcErr.ErrorNotEligibleForPromotion
		return res, nil
	}

	redisLock, err := utils.AcquireLockIfNeeded(l, l.ctx, prom, in.UserId)
	if err != nil {
		l.Errorf("try to get promotion:%d, AcquireLockIfNeeded error(%v)", in.PromotionId, err)
		res.Code = svcErr.SvcErrorSystem
		res.Message = svcErr.ErrorSystemTxt
		return nil, err
	}
	defer utils.UnlockPromotion(l.ctx, redisLock)

	// 检查是否参与了其他活动 1.非已完成 2.有效的活动 已退出的活动没领取奖励的也可以再次参加
	records, err := l.svcCtx.Dao.UserJoinRecordDao().List(l.ctx, in.UserId, db.Completed(0), db.PromotionFilterScope(
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
	))
	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().List(%v) error(%v)", in, err)
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	promotionIds := make(map[int64]struct{})
	var record model.UserJoinRecord
	for _, r := range records {
		promotionIds[r.PromotionId] = struct{}{}
		if r.PromotionId == in.PromotionId {
			record = r
		}
	}

	//查询此活动的状态
	status, _, err := getSingleManualJoinPromotionStatus(l, &record, in.UserId)
	if err != nil {
		l.Errorf("getSingleManualJoinPromotionStatus failed: %+v, userId: %d, record: %d", err, in.UserId, record.Id)
		res.Code = svcErr.SvcErrorSystem
		res.Message = svcErr.ErrorSystemTxt
		return res, nil
	}

	if status == promotion.PromotionStatus_PromotionStatusForbiddenJoin {
		res.Code = svcErr.SvcErrorHasProcessingPromotion
		res.Message = svcErr.ErrorHasProcessingPromotionTxt
		return res, nil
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
		err = l.svcCtx.Dao.UserJoinRecordDao().Save(l.ctx, &record)
		if err != nil {
			l.Errorf("dao.UserJoinRecordDao().Save(%v) error(%v)", in, err)
			res.Code = svcErr.SvcErrorMysql
			res.Message = svcErr.ErrorMysqlTxt
			return res, nil
		}
	}

	res.Code = svcErr.Success
	res.Message = svcErr.SuccessTxt
	return res, nil
}

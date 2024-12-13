package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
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

	// 检查是否参与了其他活动 1.非已完成 2.非已退出 3.有效的活动
	records, err := l.svcCtx.Dao.UserJoinRecordDao().List(l.ctx, in.UserId, db.NotQuit(0), db.UnCompleted(0), db.PromotionFilterScope(
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
	))
	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().List(%v) error(%v)", in, err)
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	walletExist, err := isPromotionGameWalletExist(l, in.UserId)
	if err != nil {
		l.Errorf("isPromotionGameWalletExist failed: %+v, userId: %d", err, in.UserId)
		res.Code = svcErr.SvcErrorRpcService
		res.Message = svcErr.ErrorRpcServiceTxt
		return res, err
	}

	for _, record := range records {
		if record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame { // 游戏活动
			if walletExist { //领取过奖励
				res.Code = svcErr.SvcErrorPromotionWalletIsNotZero
				res.Message = svcErr.ErrorPromotionWalletIsNotZeroTxt
				return res, nil
			} else if record.PromotionId == in.PromotionId {
				res.Code = svcErr.SvcErrorJoinedPromotion
				res.Message = svcErr.ErrorJoinedPromotionTxt
				return res, nil
			}
		} else if record.PromotionId == in.PromotionId { //现金活动，已参加过的
			res.Code = svcErr.SvcErrorJoinedPromotion
			res.Message = svcErr.ErrorJoinedPromotionTxt
			return res, nil
		}
	}

	err = l.svcCtx.Dao.UserJoinRecordDao().Create(l.ctx, in.UserId, in.PromotionId)
	if err != nil {
		l.Errorf("dao.UserJoinRecordDao().Create(%v) error(%v)", in, err)
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}

	res.Code = svcErr.Success
	res.Message = svcErr.SuccessTxt
	return res, nil
}

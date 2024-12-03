package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

type JoinPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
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
	if prom.Mode == int32(promotion.PromotionJoinType_PromotionJoinTypeDefault) {
		res.Code = svcErr.SvcErrorParam
		res.Message = svcErr.ErrorParamTxt
		return res, nil
	}

	// 检查是否参与了其他活动 1.非已完成 2.非已退出 2.有效的活动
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

	//Todo: 需要finance提供接口判断活动余额是否为0，为0并且该活动已完成的状态下可参加其他游戏活动
	var promotionWalletAmount int64
	//Todo: End !!

	for _, record := range records {
		if record.Promotion.JoinType == int32(promotion.PromotionMode_PromotionModeGame) {
			if promotionWalletAmount > 0 {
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

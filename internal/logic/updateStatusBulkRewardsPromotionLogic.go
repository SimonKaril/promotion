package logic

import (
	"context"
	"errors"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type UpdateStatusBulkRewardsPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateStatusBulkRewardsPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateStatusBulkRewardsPromotionLogic {
	return &UpdateStatusBulkRewardsPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateStatusBulkRewardsPromotionLogic) UpdateStatusBulkRewardsPromotion(in *promotion.UpdateStatusBulkRewardsPromotionRequest) (*promotion.UpdateStatusBulkRewardsPromotionResponse, error) {
	res := &promotion.UpdateStatusBulkRewardsPromotionResponse{BaseResp: successResp()}
	if in.Status < 1 || in.Status > 3 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	var eBulk *model.EBulkRewardsConfig
	var err error
	if in.Id > 0 {
		eBulk, err = l.svcCtx.Dao.EBulkRewardsConfigDao().Get(l.ctx, uint64(in.Id))
	} else if in.PromotionId > 0 {
		eBulk, err = l.svcCtx.Dao.EBulkRewardsConfigDao().GetByPromotionId(l.ctx, in.PromotionId)
	} else {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		}
		return res, nil
	}

	eBulk.Status = in.Status
	if err := l.svcCtx.Dao.EBulkRewardsConfigDao().Update(l.ctx, eBulk); err != nil {
		l.Errorf("UpdateStatusBulkRewardsPromotion err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	return res, nil
}

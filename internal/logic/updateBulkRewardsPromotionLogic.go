package logic

import (
	"context"
	"errors"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type UpdateBulkRewardsPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateBulkRewardsPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateBulkRewardsPromotionLogic {
	return &UpdateBulkRewardsPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateBulkRewardsPromotionLogic) UpdateBulkRewardsPromotion(in *promotion.UpdateBulkRewardsPromotionRequest) (*promotion.UpdateBulkRewardsPromotionResponse, error) {
	res := &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: successResp()}
	row, err := l.svcCtx.Dao.EBulkRewardsConfigDao().Get(l.ctx, uint64(in.Id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		}
		return res, nil
	}
	if in.PromotionId != 0 && in.PromotionId != row.PromotionId {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	prom, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, row.PromotionId)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom.Key != int32(promotion.PromotionType_PromotionTypeBulkRewards) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorPromotionKeyIsWrong, svcErr.ErrorPromotionKeyIsWrong)
		return res, nil
	}

	if in.Promotion != nil {
		startTime, resp := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, prom)
		if resp != nil {
			res.BaseResp = resp
			return res, nil
		}
		in.Promotion.EventStart = startTime
		applyPromotionUpdate(prom, in.Promotion)
	}

	if in.EBulkRewardsConfig != nil {
		mergeEBulkRow(row, in.EBulkRewardsConfig)
	}

	syncNumbers := in.EBulkRewardsConfig != nil && in.EBulkRewardsConfig.Numbers != nil

	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(l.ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			if in.Promotion == nil {
				return nil
			}
			return l.svcCtx.Dao.PromotionDao().Save(ctx, prom)
		},
		func(ctx context.Context) error {
			if in.EBulkRewardsConfig == nil {
				return nil
			}
			return l.svcCtx.Dao.EBulkRewardsConfigDao().Update(ctx, row)
		},
		func(ctx context.Context) error {
			if !syncNumbers {
				return nil
			}
			return replaceBulkRewardNumbers(ctx, l.svcCtx, row.PromotionId, row.CompanyId, in.EBulkRewardsConfig.GetNumbers())
		},
	})
	if err != nil {
		l.Errorf("UpdateBulkRewardsPromotion tx err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	out, err := l.svcCtx.Dao.EBulkRewardsConfigDao().GetWithDetails(l.ctx, row.Id, 0)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	res.EBulkRewardsConfig = dto.BulkRewardsEBulkConfigDto(out, out.Numbers)
	return res, nil
}

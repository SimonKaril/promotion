package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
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
	row, err := l.svcCtx.Dao.EBulkRewardsConfigDao().Get(l.ctx, uint64(in.Id))
	if err != nil {
		logx.WithContext(l.ctx).Errorf("UpdateBulkRewardsPromotion err: %v", err)
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	if in.PromotionId != row.PromotionId {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	prom, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, row.PromotionId)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("UpdateBulkRewardsPromotion err: %v", err)
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	if prom.Key != int32(promotion.PromotionType_PromotionTypeBulkRewards) {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)}, nil
	}
	if in.Promotion.EventStart < time.Now().UnixMilli() {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}
	startTime, resp := GetValidatedUpdateEventStart(l.ctx, in.Promotion.EventStart, in.Promotion.EventEnd, prom)
	if resp != nil {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: resp}, nil
	}
	in.Promotion.EventStart = startTime
	response, bankTypeList, _ := CheckAward(l.svcCtx, l.ctx, in.EBulkRewardsConfig)
	if response != nil {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: response}, nil
	}
	in.Promotion.BankTypeList = bankTypeList
	applyPromotionUpdate(prom, in.Promotion)
	mergeEBulkRow(row, in.EBulkRewardsConfig)
	if respIds := FillEBulkAwardsBankTypeListIDs(l.ctx, l.svcCtx, row.CompanyId, row); respIds != nil {
		return &promotion.UpdateBulkRewardsPromotionResponse{BaseResp: resp}, nil
	}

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
			if in.EBulkRewardsConfig != nil && in.EBulkRewardsConfig.Numbers != nil && len(in.EBulkRewardsConfig.Numbers) > 0 {
				return nil
			}
			return replaceBulkRewardNumbers(ctx, l.svcCtx, row.PromotionId, row.CompanyId, in.EBulkRewardsConfig.GetNumbers())
		},
	})
	if err != nil {
		l.Errorf("UpdateBulkRewardsPromotion tx err: %v", err)
		return &promotion.UpdateBulkRewardsPromotionResponse{
			BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt),
		}, nil
	}

	out, err := l.svcCtx.Dao.EBulkRewardsConfigDao().GetWithDetails(l.ctx, row.Id, 0)
	if err != nil {
		return &promotion.UpdateBulkRewardsPromotionResponse{
			BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt),
		}, nil
	}
	return &promotion.UpdateBulkRewardsPromotionResponse{
		BaseResp:           successResp(),
		EBulkRewardsConfig: dto.BulkRewardsEBulkConfigDto(out, out.Numbers, out.Promotion),
	}, nil
}

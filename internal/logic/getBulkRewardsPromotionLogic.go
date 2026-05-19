package logic

import (
	"context"
	"errors"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type GetBulkRewardsPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetBulkRewardsPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetBulkRewardsPromotionLogic {
	return &GetBulkRewardsPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetBulkRewardsPromotionLogic) GetBulkRewardsPromotion(in *promotion.GetBulkRewardsPromotionRequest) (*promotion.GetBulkRewardsPromotionResponse, error) {
	res := &promotion.GetBulkRewardsPromotionResponse{BaseResp: successResp()}
	if in.Id == 0 && in.PromotionId == 0 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	row, err := l.svcCtx.Dao.EBulkRewardsConfigDao().GetWithDetails(l.ctx, uint64(in.Id), in.PromotionId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		}
		return res, nil
	}
	if row.Promotion.Key != int32(promotion.PromotionType_PromotionTypeBulkRewards) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorPromotionKeyIsWrong, svcErr.ErrorPromotionKeyIsWrong)
		return res, nil
	}
	promotionCountMap, _ := getTransactionCountByPromotionIds(l.svcCtx, l.ctx, []int64{in.PromotionId})
	var actNum int64 = 0
	if _, ok := promotionCountMap[in.PromotionId]; ok {
		actNum = promotionCountMap[in.PromotionId]
	}
	res.BulkRewardsPromotion = bulkRewardsItemToProto(l.ctx, l.svcCtx, row, true, actNum)
	return res, nil
}

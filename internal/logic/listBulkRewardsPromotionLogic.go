package logic

import (
	"context"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListBulkRewardsPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListBulkRewardsPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBulkRewardsPromotionLogic {
	return &ListBulkRewardsPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListBulkRewardsPromotionLogic) ListBulkRewardsPromotion(in *promotion.ListBulkRewardsPromotionRequest) (*promotion.ListBulkRewardsPromotionResponse, error) {
	res := &promotion.ListBulkRewardsPromotionResponse{BaseResp: successResp()}
	scopes := listBulkRewardsScopes(in)
	rows, total, err := l.svcCtx.Dao.EBulkRewardsConfigDao().ListWithPromotionAndNumbers(l.ctx, scopes...)
	if err != nil {
		l.Errorf("ListBulkRewardsPromotion err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	list := make([]*promotion.BulkRewardsPromotion, 0, len(rows))
	var pIds []int64
	for _, row := range rows {
		pIds = append(pIds, row.PromotionId)
	}
	promotionCountMap, _ := getTransactionCountByPromotionIds(l.svcCtx, l.ctx, pIds)
	for i := range rows {
		var actNum int64 = 0
		if _, ok := promotionCountMap[rows[i].PromotionId]; ok {
			actNum = promotionCountMap[rows[i].PromotionId]
		}
		list = append(list, bulkRewardsItemToProto(l.ctx, l.svcCtx, &rows[i], in.ConfigNumbers, actNum))
	}
	res.List = list
	res.Pagination = &promotion.Pagination{
		Page:     in.Pagination.Page,
		PageSize: in.Pagination.PageSize,
		Total:    total,
	}
	return res, nil
}

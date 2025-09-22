package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListPromotionByTransactionIdsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPromotionByTransactionIdsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPromotionByTransactionIdsLogic {
	return &ListPromotionByTransactionIdsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPromotionByTransactionIdsLogic) ListPromotionByTransactionIds(in *promotion.ListPromotionByTransactionIdsRequest) (*promotion.ListPromotionByTransactionIdsResponse, error) {
	promIdMapProm := make(map[int64]*model.Promotion)
	tranIdMapPromId := make(map[string]int64)
	sqlTranIds := make([]string, 0)
	for _, tranId := range in.TransactionIds {
		// 理论上tranId都是由promotionTransaction.GetUniqueKey()生成的，并不是promotionTransaction的transactionId

		// ParseUniqueKey用于兼容老数据，新的uniqueKey都是根据md5生成的不可逆
		_, promotionId, _, err := model.ParseUniqueKey(tranId)
		if err == nil {
			promIdMapProm[promotionId] = nil
			tranIdMapPromId[tranId] = promotionId
			continue
		}

		sqlTranIds = append(sqlTranIds, tranId)
	}

	if len(sqlTranIds) > 0 {
		trans, err := l.svcCtx.Dao.PromotionTransactionDao().ListByUniqueKeys(l.ctx, sqlTranIds)
		if err != nil {
			l.Errorf("get promotion transaction err: %+v", err)
		}

		for _, t := range trans {
			promIdMapProm[t.PromotionId] = nil
			tranIdMapPromId[t.NewUniqueKey] = t.PromotionId
		}
	}

	idList := make([]int64, 0, len(promIdMapProm))
	for id := range promIdMapProm {
		idList = append(idList, id)
	}
	proms, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.IdsScope(idList), db.UnScoped())
	if err != nil {
		l.Errorf("list promotion err: %+v", err)
		return &promotion.ListPromotionByTransactionIdsResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	for _, prom := range proms {
		promIdMapProm[prom.Id] = &prom
	}

	res := map[string]*promotion.Promotion{}
	for tranId, promId := range tranIdMapPromId {
		if prom, ok := promIdMapProm[promId]; ok {
			res[tranId] = dto.PromotionDto(prom)
		}
	}

	return &promotion.ListPromotionByTransactionIdsResponse{BaseResp: successResp(), PromotionMap: res}, nil
}

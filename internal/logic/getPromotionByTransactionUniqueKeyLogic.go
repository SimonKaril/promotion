package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionByTransactionUniqueKeyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionByTransactionUniqueKeyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionByTransactionUniqueKeyLogic {
	return &GetPromotionByTransactionUniqueKeyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionByTransactionUniqueKeyLogic) GetPromotionByTransactionUniqueKey(in *promotion.GetPromotionByTransactionUniqueKeyRequest) (*promotion.GetPromotionByTransactionUniqueKeyResponse, error) {
	res := promotion.GetPromotionByTransactionUniqueKeyResponse{}

	// ParseUniqueKey用于兼容老数据，新的uniqueKey都是根据md5生成的不可逆
	transactionId, promId, condId, err := model.ParseUniqueKey(in.TransactionUniqueKey)
	if err == nil {
		info, err := l.svcCtx.Dao.PromotionTransactionDao().GetByModel(l.ctx, model.PromotionTransaction{TransactionId: transactionId, PromotionId: promId, ConditionId: condId})
		if err != nil {
			logx.Errorf("GetByModel failed. err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.BaseResp = successResp()
		if info.Extra.Data().PromotionSnapshot != nil {
			res.Promotion = dto.PromotionDto(info.Extra.Data().PromotionSnapshot)
		}

		return &res, nil
	}

	info, err := l.svcCtx.Dao.PromotionTransactionDao().GetByUniqueKey(l.ctx, in.TransactionUniqueKey)
	if err != nil {
		logx.Errorf("GetByUniqueKey failed. err: %+v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return &res, nil
	}

	res.BaseResp = successResp()
	if info.Extra.Data().PromotionSnapshot != nil {
		res.Promotion = dto.PromotionDto(info.Extra.Data().PromotionSnapshot)
	}

	return &res, nil
}

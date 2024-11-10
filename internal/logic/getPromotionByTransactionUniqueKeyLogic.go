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

	transactionId, promId, condId, err := model.ParseUniqueKey(in.TransactionUniqueKey)
	if err != nil {
		return &promotion.GetPromotionByTransactionUniqueKeyResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	info, err := l.svcCtx.Dao.PromotionTransactionDao().GetByUniqueKey(l.ctx, transactionId, promId, condId)
	if err != nil {
		logx.Errorf("get promotion transaction failed. err: %+v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return &res, nil
	}

	res.BaseResp = successResp()
	if info.Extra.Data().PromotionSnapshot != nil {
		res.Promotion = dto.PromotionDto(info.Extra.Data().PromotionSnapshot)
	}

	return &res, nil
}

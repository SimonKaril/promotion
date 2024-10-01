package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeletePromotionReferLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeletePromotionReferLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePromotionReferLogic {
	return &DeletePromotionReferLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeletePromotionReferLogic) DeletePromotionRefer(in *promotion.DeletePromotionReferRequest) (*promotion.DeletePromotionReferResponse, error) {
	err := l.svcCtx.Dao.PromotionReferDao().DeleteByPromotionId(l.ctx, in.PromotionId)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("delete promotion refer error: %+v", err)
		return &promotion.DeletePromotionReferResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	return &promotion.DeletePromotionReferResponse{BaseResp: successResp()}, nil
}

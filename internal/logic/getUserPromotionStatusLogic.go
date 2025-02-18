package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/logic/promotionStatus"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserPromotionStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserPromotionStatusLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserPromotionStatusLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserPromotionStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserPromotionStatusLogic {
	return &GetUserPromotionStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserPromotionStatusLogic) GetUserPromotionStatus(in *promotion.GetUserPromotionStatusRequest) (*promotion.GetUserPromotionStatusResponse, error) {
	res := &promotion.GetUserPromotionStatusResponse{
		BaseResp: packageBaseResponse(svcErr.Success, svcErr.SuccessTxt),
	}

	//获取要查询的活动
	promotions, _, err := l.GetSvcCtx().Dao.PromotionDao().List(l.GetCtx(), db.IdsScope(in.PromotionIds), db.UnScoped())
	if err != nil {
		l.Errorf("GetUserPromotionStatus.PromotionDao List failed: %+v, userId: %d", err, in.UserId)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	stats, err := promotionStatus.GetUserPromotionStatuses(l, promotions, in.UserId)
	if errors.Is(err, promotionStatus.MySqlError) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	} else if errors.Is(err, promotionStatus.RpcError) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	res.Items = stats
	return res, nil
}

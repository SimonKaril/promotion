package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPromotionLogic {
	return &ListPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPromotionLogic) ListPromotion(in *promotion.ListPromotionRequest) (*promotion.ListPromotionResponse, error) {
	in.Pagination = paginationCheck(in.Pagination)

	scopes := []db.Scopef{db.PaginationScope(pageTo(in.Pagination)), db.PromotionTypeScope(in.Type)}
	if in.CompanyId > 0 {
		scopes = append(scopes, db.PromotionCompanyScope(in.CompanyId))
	}
	if in.ShowNonExpired { //非过期的活动
		scopes = append(scopes, db.EventEndTimeAfterScope(time.Now().UnixMilli()))
	}

	list, total, err := l.svcCtx.Dao.PromotionDao().ListWithBankList(l.ctx, in.UserBankTypeList, scopes...)
	if err != nil {
		l.Errorf("list promotion failed, err:%v.", err)
		return &promotion.ListPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	in.Pagination.Total = total

	return &promotion.ListPromotionResponse{BaseResp: successResp(), PromotionList: dto.PromotionListDto(list), Pagination: in.Pagination}, nil
}

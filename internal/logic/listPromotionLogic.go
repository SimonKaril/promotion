package logic

import (
	"context"

	"github.com/goccy/go-json"

	"time"

	"git.168tzi.com/cash/common/utils"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"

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

	if len(in.PromotionIds) > 0 {
		in.Pagination.PageSize = int64(len(in.PromotionIds))
	}
	scopes := []db.Scopef{db.PaginationScope(pageTo(in.Pagination)), db.PromotionTypeScope(in.Type)}
	if in.CompanyId > 0 {
		scopes = append(scopes, db.PromotionCompanyScope(in.CompanyId))
	}
	if in.ShowNonExpired && in.Filter == 0 { //非过期的活动
		scopes = append(scopes, db.EventEndTimeAfterScope(time.Now().UnixMilli()))
	}
	if in.MemberType != 0 {
		scopes = append(scopes, instrument.WithMemberTypes(in.MemberType))
	}
	if len(in.PromotionIds) > 0 {
		scopes = append(scopes, db.PromotionIdsScope(in.PromotionIds))
	}
	if in.Key != 0 {
		scopes = append(scopes, db.PromotionKeyScope(in.Key))
	}
	scopes = append(scopes, db.PromotionKeyNotInScope([]int32{int32(promotion.PromotionType_PromotionTypeBulkRewards)}))
	if in.Filter >= 1 {
		switch in.Filter {
		case 2:
			scopes = append(scopes, db.EventTimeScope(time.Now().UnixMilli()))
		case 3:
			scopes = append(scopes, db.EventEndTimeAfterScope(time.Now().UnixMilli()))
		case 4:
			scopes = append(scopes, db.EventEndTimeBeforeScope(time.Now().UnixMilli()))
		}
	}
	if len(in.Currencies) > 0 {
		jsonBytes, _ := json.Marshal(in.Currencies)
		scopes = append(scopes, db.Where("JSON_OVERLAPS(currency_code, ?)", utils.B2S(jsonBytes)))
	}
	if in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeAll && in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeUnknown {
		scopes = append(scopes, db.ShowSwitchScope(in.ShowSwitchType))
	}

	list, total, err := l.svcCtx.Dao.PromotionDao().ListWithBankType(l.ctx, in.UserBankTypeList, scopes...)
	if err != nil {
		l.Errorf("list promotion failed, err:%v.", err)
		return &promotion.ListPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	in.Pagination.Total = total

	return &promotion.ListPromotionResponse{BaseResp: successResp(), PromotionList: dto.PromotionListDto(list), Pagination: in.Pagination}, nil
}

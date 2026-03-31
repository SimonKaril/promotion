package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPromotionExternalLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPromotionExternalLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPromotionExternalLogic {
	return &ListPromotionExternalLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPromotionExternalLogic) ListPromotionExternal(in *promotion.ListPromotionExternalRequest) (*promotion.ListPromotionExternalResponse, error) {
	scopes := make([]db.Scopef, 0)
	if in.ShowNonExpired { //非过期的活动
		scopes = append(scopes, db.EventEndTimeAfterScope(time.Now().UnixMilli()))
	}
	if in.MemberType != 0 {
		scopes = append(scopes, instrument.WithMemberTypes(in.MemberType))
	}
	if in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeAll && in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeUnknown {
		scopes = append(scopes, db.ShowSwitchScope(in.ShowSwitchType))
	}

	list, _, err := l.svcCtx.Dao.PromotionDao().ListWithBankType(l.ctx, in.UserBankTypeList, scopes...)
	if err != nil {
		l.Errorf("list promotion external failed, err:%v.", err)
		return &promotion.ListPromotionExternalResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	return &promotion.ListPromotionExternalResponse{BaseResp: successResp(), PromotionList: dto.PromotionListDto(list)}, nil

}

package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/promEnum"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListInteractivePromotionsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListInteractivePromotionsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListInteractivePromotionsLogic {
	return &ListInteractivePromotionsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListInteractivePromotionsLogic) ListInteractivePromotions(in *promotion.ListInteractivePromotionsRequest) (*promotion.ListInteractivePromotionResponse, error) {
	now := time.Now().UnixMilli()
	keys := promEnum.ListInteractivePromotionKeys()

	scopes := []db.Scopef{
		db.PromotionKeyInScope(keys),
		db.PromotionCompanyScope(in.CompanyId),
	}
	if in.MemberType != 0 {
		scopes = append(scopes, instrument.WithMemberTypes(in.MemberType))
	}
	if in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeAll && in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeUnknown {
		scopes = append(scopes, db.ShowSwitchScope(in.ShowSwitchType))
	}

	promotions, _, err := l.svcCtx.Dao.PromotionDao().ListWithBankType(l.ctx, in.UserBankTypeList, scopes...)
	if err != nil {
		return &promotion.ListInteractivePromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	resp := &promotion.ListInteractivePromotionResponse{}
	for _, p := range promotions {
		switch p.Key {
		case int32(promotion.PromotionType_PromotionTypeLuckyWheel):
			m, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, p.Id)
			if err != nil {
				continue
			}
			// 对于轮盘送，活动开始时间-抽奖结束时间
			if m.Promotion.EventStart <= now &&
				((m.Extra.Data().DrawEndTime > 0 && m.Extra.Data().DrawEndTime >= now) ||
					// 这里为了兼容旧数据，如果没有设置抽奖结束时间，则使用活动结束时间
					m.Promotion.EventEnd >= now) {
				resp.LuckyWheelPromotion = dto.LuckyWheelPromotionDto(m)
			}
		}
	}
	resp.BaseResp = successResp()

	return resp, nil
}

package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"gorm.io/gorm"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListValidPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListValidPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListValidPromotionLogic {
	return &ListValidPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListValidPromotionLogic) ListValidPromotion(in *promotion.ListValidPromotionRequest) (*promotion.ListValidPromotionResponse, error) {
	if in.CompanyId <= 0 && len(in.PromotionIds) == 0 {
		return &promotion.ListValidPromotionResponse{
			BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt),
		}, nil
	}
	scopes := []db.Scopef{
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
		func(db *gorm.DB) *gorm.DB {
			if in.CompanyId > 0 {
				db = db.Where("promotion.company_id = ?", in.CompanyId)
			}
			if len(in.PromotionIds) > 0 {
				db = db.Where("promotion.id IN (?)", in.PromotionIds)
			}
			return db
		},
	}
	if in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeAll && in.ShowSwitchType != promotion.ShowSwitchType_ShowSwitchTypeUnknown {
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB {
			return db.Where("promotion.show_switch = ?", in.ShowSwitchType)
		})
	}

	promotions, _, err := l.svcCtx.Dao.PromotionDao().ListWithBankType(l.ctx, in.UserBankTypeList, scopes...)
	if err != nil {
		l.Errorf("ListValidPromotion err: %v", err)
		return &promotion.ListValidPromotionResponse{
			BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt),
		}, nil
	}

	return &promotion.ListValidPromotionResponse{
		BaseResp:      successResp(),
		PromotionList: dto.PromotionListDto(promotions),
	}, nil
}

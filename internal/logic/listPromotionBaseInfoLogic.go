package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListPromotionBaseInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPromotionBaseInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPromotionBaseInfoLogic {
	return &ListPromotionBaseInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPromotionBaseInfoLogic) ListPromotionBaseInfo(in *promotion.ListPromotionBaseInfoRequest) (*promotion.ListPromotionBaseInfoResponse, error) {
	res := &promotion.ListPromotionBaseInfoResponse{BaseResp: successResp()}

	proms, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.Where("id IN (?)", in.PromotionIds))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			l.Logger.Infof("ListPromotionBaseInfo not found: %v in: %v", err, in)
			return &promotion.ListPromotionBaseInfoResponse{
				BaseResp: packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt),
			}, nil
		}
		l.Errorf("ListPromotionBaseInfo error: %v in: %v", err, in)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Proms = make([]*promotion.Promotion, 0, len(proms))
	for _, prom := range proms {
		res.Proms = append(res.Proms, dto.PromotionDto(&prom))
	}

	return res, nil
}

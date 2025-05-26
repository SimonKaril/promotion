package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionBaseInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionBaseInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionBaseInfoLogic {
	return &GetPromotionBaseInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionBaseInfoLogic) GetPromotionBaseInfo(in *promotion.GetPromotionBaseInfoRequest) (*promotion.GetPromotionBaseInfoResponse, error) {
	res := &promotion.GetPromotionBaseInfoResponse{BaseResp: successResp()}

	prom, err := l.svcCtx.Dao.PromotionDao().Get(l.ctx, in.PromotionId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			l.Logger.Infof("GetPromotionBaseInfo not found: %v in: %v", err, in)
			return &promotion.GetPromotionBaseInfoResponse{
				BaseResp: packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt),
				Prom:     &promotion.Promotion{},
			}, nil
		}
		l.Errorf("GetPromotionBaseInfo error: %v in: %v", err, in)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Prom = dto.PromotionDto(prom)

	return res, nil
}

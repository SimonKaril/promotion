package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/datatypes"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateExternalPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateExternalPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateExternalPromotionLogic {
	return &CreateExternalPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateExternalPromotionLogic) validatePromotionRequest(in *promotion.CreateExternalPromotionRequest) *promotion.BaseResponse {
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	return nil
}

func (l *CreateExternalPromotionLogic) CreateExternalPromotion(in *promotion.CreateExternalPromotionRequest) (*promotion.CreateExternalPromotionResponse, error) {
	res := &promotion.CreateExternalPromotionResponse{BaseResp: successResp()}
	if resp := l.validatePromotionRequest(in); resp != nil {
		res.BaseResp = resp
		return res, nil
	}

	prom := model.Promotion{
		Key:         int32(promotion.PromotionType_PromotionTypeExternal),
		CompanyId:   in.Promotion.CompanyId,
		EventStart:  in.Promotion.EventStart,
		EventEnd:    in.Promotion.EventEnd,
		ImageLink:   in.Promotion.ImageLink,
		Title:       in.Promotion.Title,
		Description: in.Promotion.Description,
	}

	err := l.svcCtx.Dao.PromotionDao().Save(l.ctx, &prom)
	if err != nil {
		l.Errorf("PromotionDao.Save error:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	// 记录操作日志
	go l.RecordOperationLog(m, in.Promotion.CompanyId)
	res.Promotion = promotion.
	return res, nil
}

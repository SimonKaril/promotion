package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/promEnum"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionLogic {
	return &GetPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionLogic) GetPromotion(in *promotion.GetPromotionRequest) (*promotion.GetPromotionResponse, error) {
	res := promotion.GetPromotionResponse{}

	switch in.Key {
	case promEnum.DepositPromotionKey:
		prom, err := l.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			logx.Errorf("get deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.DepositPromotion = dto.DepositPromotionDto(prom)
	case promEnum.FirstDepositPromotionKey:
		prom, err := l.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			logx.Errorf("get first deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.FirstDepositPromotion = dto.FirstDepositPromotionDto(prom)
	case promEnum.RegisterPromotionKey:
		prom, err := l.svcCtx.Dao.RegisterPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			logx.Errorf("get register promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.RegisterPromotion = dto.RegisterPromotionDto(prom)
	case promEnum.InvitePromotionKey:
		prom, err := l.svcCtx.Dao.UserInvitePromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			logx.Errorf("get invite promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.InvitationPromotion = dto.InvitePromotionDto(prom)
	case promEnum.LuckyWheelPromotionKey:
		prom, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			logx.Errorf("get lucky wheel promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.LuckyWheelPromotion = dto.LuckyWheelPromotionDto(prom)
	default:
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return &res, nil
	}

	res.BaseResp = successResp()

	return &res, nil
}

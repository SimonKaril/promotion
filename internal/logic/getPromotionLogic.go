package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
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
	case promotion.PromotionType_PromotionTypeDeposit:
		prom, err := l.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.DepositPromotion = dto.DepositPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeFirstDeposit:
		prom, err := l.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get first deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.FirstDepositPromotion = dto.FirstDepositPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeRegister:
		prom, err := l.svcCtx.Dao.RegisterPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get register promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.RegisterPromotion = dto.RegisterPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeInvite:
		prom, err := l.svcCtx.Dao.UserInvitePromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get invite promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.InvitationPromotion = dto.InvitePromotionDto(prom)
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		prom, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get lucky wheel promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.LuckyWheelPromotion = dto.LuckyWheelPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeExternal:
		prom, err := l.svcCtx.Dao.ExternalPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get external promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.ExternalPromotion = dto.ExternalPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeSignIn:
		prom, err := l.svcCtx.Dao.SignInPromotionDao().GetByPromotionId(l.ctx, in.Id)
		if err != nil {
			l.Errorf("get sign in promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.SignInPromotion = dto.SignInPromotionDto(prom)
	default:
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return &res, nil
	}

	res.BaseResp = successResp()

	return &res, nil
}

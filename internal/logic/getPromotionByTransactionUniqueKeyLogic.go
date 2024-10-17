package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionByTransactionUniqueKeyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionByTransactionUniqueKeyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionByTransactionUniqueKeyLogic {
	return &GetPromotionByTransactionUniqueKeyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionByTransactionUniqueKeyLogic) GetPromotionByTransactionUniqueKey(in *promotion.GetPromotionByTransactionUniqueKeyRequest) (*promotion.GetPromotionByTransactionUniqueKeyResponse, error) {
	res := promotion.GetPromotionByTransactionUniqueKeyResponse{}

	_, promotionId, _, err := model.ParseUniqueKey(in.TransactionUniqueKey)
	if err != nil {
		return &promotion.GetPromotionByTransactionUniqueKeyResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}
	switch in.Key {
	case promotion.PromotionType_PromotionTypeDeposit:
		prom, err := l.svcCtx.Dao.DepositPromotionDao().GetByPromotionId(l.ctx, promotionId)
		if err != nil {
			logx.Errorf("get deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.DepositPromotion = dto.DepositPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeFirstDeposit:
		prom, err := l.svcCtx.Dao.FirstDepositPromotionDao().GetByPromotionId(l.ctx, promotionId)
		if err != nil {
			logx.Errorf("get first deposit promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.FirstDepositPromotion = dto.FirstDepositPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeRegister:
		prom, err := l.svcCtx.Dao.RegisterPromotionDao().GetByPromotionId(l.ctx, promotionId)
		if err != nil {
			logx.Errorf("get register promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.RegisterPromotion = dto.RegisterPromotionDto(prom)
	case promotion.PromotionType_PromotionTypeInvite:
		prom, err := l.svcCtx.Dao.UserInvitePromotionDao().GetByPromotionId(l.ctx, promotionId)
		if err != nil {
			logx.Errorf("get invite promotion err: %+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return &res, nil
		}
		res.InvitationPromotion = dto.InvitePromotionDto(prom)
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		prom, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, promotionId)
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

package logic

import (
	"context"
	"errors"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/gorm"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserPromotionAmountFlowLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserPromotionAmountFlowLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetUserPromotionAmountFlowLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetUserPromotionAmountFlowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserPromotionAmountFlowLogic {
	return &GetUserPromotionAmountFlowLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserPromotionAmountFlowLogic) GetUserPromotionAmountFlow(in *promotion.GetUserPromotionAmountFlowRequest) (*promotion.GetUserPromotionAmountFlowResponse, error) {
	res := &promotion.GetUserPromotionAmountFlowResponse{BaseResp: successResp()}

	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorNoAvailablePromotion, svcErr.ErrorNoAvailablePromotionTxt)
		return res, nil
	}

	userAmountFlow, err := l.svcCtx.Dao.UserAmountFlowDao().GetByModel(l.ctx, &model.UserAmountFlow{
		UserId:      in.UserId,
		PromotionId: prom.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			l.Errorf("UserAmountFlowDao.ListByUserId error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		}

		return res, nil
	}

	res.Currency = userAmountFlow.Currency
	res.Id = userAmountFlow.Id
	res.WithdrawInitialAmountFlow = userAmountFlow.WithdrawAmountFlow.String()
	res.DepositTotalAmount = "0"
	res.WithdrawRequireAmountFlow = "0"
	res.PromotionId = userAmountFlow.PromotionId

	return res, nil
}

func GetAvailableLuckyWheelPromotion(ctx context.Context, l types.Logic, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	promotions, _, err := l.GetSvcCtx().Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventTimeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := l.GetSvcCtx().Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotions[0].Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

func GetCompanyLatestLuckyWheelPromotion(ctx context.Context, l types.Logic, companyId int64) (*model.LuckyWheelPromotion, error) {
	prom, err := l.GetSvcCtx().Dao.PromotionDao().GetByModel(ctx, nil,
		db.PromotionCompanyScope(companyId),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)),
		db.EventStartTimeBeforeScope(time.Now().UnixMilli()),
		db.DescOrder("id"))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if prom.Id == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := l.GetSvcCtx().Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, prom.Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

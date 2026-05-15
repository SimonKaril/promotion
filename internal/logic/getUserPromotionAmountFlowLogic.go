package logic

import (
	"context"
	"errors"
	"time"

	"git.168tzi.com/cash/common/cashlog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/gorm"

	"github.com/shopspring/decimal"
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

	if in.WithdrawRequireAmountFlow == "" || in.Currency == "" || in.UserId == 0 || in.CompanyId == 0 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorNoAvailablePromotion, svcErr.ErrorNoAvailablePromotionTxt)
		return res, nil
	}

	withdrawRequireAmountFlow, _ := decimal.NewFromString(in.WithdrawRequireAmountFlow)

	userAmountFlow, err := l.svcCtx.Dao.UserAmountFlowDao().GetByModel(l.ctx, &model.UserAmountFlow{
		UserId:      in.UserId,
		PromotionId: prom.PromotionId,
		Currency:    in.Currency,
	})
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			l.Errorf("GetUserPromotionAmountFlow UserAmountFlowDao.ListByUserId error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
		userAmountFlow = &model.UserAmountFlow{
			UserId:             in.UserId,
			PromotionId:        prom.PromotionId,
			Currency:           in.Currency,
			WithdrawAmountFlow: decimal.Zero.Sub(withdrawRequireAmountFlow),
			CurrentAmountFlow:  decimal.Zero.Sub(withdrawRequireAmountFlow),
		}
		err = l.svcCtx.Dao.UserAmountFlowDao().Save(l.ctx, userAmountFlow)
		if err != nil && !utils.IsDuplicateKeyError(err) {
			l.Errorf("GetUserPromotionAmountFlow UserAmountFlowDao.Create error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}

		res.Currency = in.Currency
		res.WithdrawInitialAmountFlow = userAmountFlow.WithdrawAmountFlow.String()
		res.WithdrawRequireAmountFlow = "0"
		res.DepositTotalAmount = "0"
		res.PromotionId = prom.PromotionId

		return res, nil
	}

	naturalPeriod, err := GetNaturalPeriod(prom, in.Currency)
	if err != nil {
		l.Errorf("GetUserPromotionAmountFlow getNaturalPeriod error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorLuckyWheelRequirePrizeListCount, svcErr.ErrorLuckyWheelRequirePrizeListCount)
		return res, nil
	}
	lastUpdateTime := userAmountFlow.UpdateTime
	if !ValidateLastTime(lastUpdateTime, naturalPeriod, in.Timezone) {
		userAmountFlow.WithdrawAmountFlow = userAmountFlow.CurrentAmountFlow
		err = l.svcCtx.Dao.UserAmountFlowDao().Save(l.ctx, userAmountFlow)
		if err != nil && !utils.IsDuplicateKeyError(err) {
			l.Errorf("GetUserPromotionAmountFlow UserAmountFlowDao.Update error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
	}

	res.Currency = userAmountFlow.Currency
	res.Id = userAmountFlow.Id
	res.WithdrawInitialAmountFlow = userAmountFlow.WithdrawAmountFlow.String()
	res.DepositTotalAmount = "0"
	res.WithdrawRequireAmountFlow = "0"
	res.PromotionId = userAmountFlow.PromotionId

	return res, nil
}

// 返回抽奖时间未结束的活动列表
func filterLuckyWheelPromotionByDrawEndTime(ctx context.Context, l types.Logic, proms []model.Promotion, happenedTime int64) []model.LuckyWheelPromotion {
	promotionIds := make([]int64, 0, len(proms))
	for _, promotion := range proms {
		promotionIds = append(promotionIds, promotion.Id)
	}
	luckyWheelPromotions, err := l.GetSvcCtx().Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.ListByPromotionIds err: %v", err)
		return nil
	}
	var newLuckyWheelPromotions []model.LuckyWheelPromotion
	for _, lwp := range luckyWheelPromotions {
		if lwp.Extra.Data().DrawEndTime > 0 && lwp.Extra.Data().DrawEndTime >= happenedTime {
			newLuckyWheelPromotions = append(newLuckyWheelPromotions, lwp)
		}
	}
	return newLuckyWheelPromotions
}

func GetAvailableLuckyWheelPromotion(ctx context.Context, l types.Logic, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	promotions, _, err := l.GetSvcCtx().Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventStartTimeBeforeScope(happenedTime),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		cashlog.WithContext(ctx).BizWarnf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	lwps := filterLuckyWheelPromotionByDrawEndTime(ctx, l, promotions, happenedTime)
	if len(lwps) == 0 {
		cashlog.WithContext(ctx).BizWarnf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	return &lwps[0], nil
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
		cashlog.WithContext(ctx).BizWarnf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}

	luckyWheelPromotion, err := l.GetSvcCtx().Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, prom.Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}

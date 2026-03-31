package logic

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/utils"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	"github.com/zeromicro/go-zero/core/logx"
)

type SignInLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *SignInLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewSignInLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SignInLogic {
	return &SignInLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SignInLogic) SignIn(in *promotion.SignInRequest) (*promotion.BaseResponse, error) {
	res := successResp()
	// 加锁
	redisLock, err := utils.CommonLock(l, l.ctx, getSignInKey(in.UserId))
	if err != nil {
		l.Errorf("try to lock user:%d, CommonLock error(%v)", in.UserId, err)
		res.Code = svcErr.SvcErrorTryAgain
		res.Message = svcErr.ErrorTryAgainTxt
		return res, nil
	}
	defer utils.Unlock(l.ctx, redisLock)

	prom, err := getAvailableSignInPromotion(l.ctx, l.svcCtx, in.CompanyId, in.MemberType, in.BankType, promotion.ShowSwitchType_ShowSwitchTypeAll)
	if err != nil {
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}
	if prom == nil {
		res.Code = svcErr.SvcErrorNoAvailablePromotion
		res.Message = svcErr.ErrorNoAvailablePromotionTxt
		return res, nil
	}
	if in.UserCreateTime < prom.Promotion.MemberCreateStart || in.UserCreateTime > prom.Promotion.MemberCreateEnd {
		res.Code = svcErr.SvcErrorPermission
		res.Message = svcErr.ErrorPermissionTxt
		return res, nil
	}
	//拿到最近的一次签到记录
	signInRecord, err := l.svcCtx.Dao.SignInRecordDao().GetByModel(l.ctx, &model.UserSignInRecord{
		UserID:      in.UserId,
		PromotionID: prom.PromotionId,
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		res.Code = svcErr.SvcErrorMysql
		res.Message = svcErr.ErrorMysqlTxt
		return res, nil
	}
	manualSignIn := prom.Extra.Data().ManualSignIn
	f := func(signDays, id int64, del bool) (*promotion.BaseResponse, error) {
		var err error
		err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(l.ctx, []func(ctx context.Context) error{
			func(ctx context.Context) error {
				go l.RecordOperationLog(in, manualSignIn, signDays, prom.PromotionId)
				return nil
			},
			func(ctx context.Context) error {
				if del {
					err = l.svcCtx.Dao.SignInRecordDao().Del(ctx, &model.UserSignInRecord{ID: id})
					return err
				}
				return nil
			},
			func(ctx context.Context) error {
				r := model.UserSignInRecord{
					UserID:      in.UserId,
					PromotionID: prom.PromotionId,
					CompanyID:   in.CompanyId,
					SignDays:    signDays,
				}
				if !del {
					r.ID = id
				}
				err = l.svcCtx.Dao.SignInRecordDao().Save(ctx, &r)
				return err
			},
		})
		if err != nil {
			logx.WithContext(l.ctx).Errorf("signIn promotion fail, %v", err)
			res.Code = svcErr.SvcErrorMysql
			res.Message = svcErr.ErrorMysqlTxt
		}
		return res, nil
	}
	//如果是空的，直接生成一个签到记录即可
	if signInRecord.ID == 0 {
		return f(1, 0, false)
	}
	//如果有签到记录
	lastSignTime := time.UnixMilli(signInRecord.CreateTime).AddDate(0, 0, int(signInRecord.SignDays-1))
	firstSignDaySub := utils.CalculateTimeDayDifference(signInRecord.CreateTime, time.Now().UnixMilli(), in.Timezone)
	lastSignDaySub := utils.CalculateTimeDayDifference(lastSignTime.UnixMilli(), time.Now().UnixMilli(), in.Timezone)
	l.Infof("User:%d Sign in, lastSignTime: %s, firstSignDaySub: %d, lastSignDaySub: %d", in.UserId, lastSignTime, firstSignDaySub, lastSignDaySub)
	if prom.Extra.Data().ManualSignIn { //如果是手动签，判断是否要重启周期
		if lastSignDaySub == 0 { //重复签到，直接返回
			return res, nil
		}
		if int32(lastSignDaySub) >= 2 { //重启周期, 断签了
			return f(1, signInRecord.ID, true)
		}
		if int32(firstSignDaySub) >= prom.Extra.Data().SignInPeriod { //重启周期，上一次周期结束了
			return f(1, signInRecord.ID, true)
		}
		return f(signInRecord.SignDays+1, signInRecord.ID, false)
	} else { //如果是非手动签
		if int32(firstSignDaySub) >= prom.Extra.Data().SignInPeriod { //需要判断是否当前周期已结束，若结束重新记录
			return f(1, signInRecord.ID, true)
		}

		return res, nil
	}
}

func getSignInKey(userId int64) string {
	return fmt.Sprintf("sign-in:user:%d", userId)
}

func getAvailableSignInPromotion(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64, memberType int32, bankType string, showSwitchType promotion.ShowSwitchType) (*model.SignInPromotion, error) {
	scopes := make([]db.Scopef, 0)
	if companyId != 0 {
		scopes = append(scopes, db.Where("company_id", companyId))
	}
	if memberType != 0 {
		scopes = append(scopes, instrument.WithMemberTypes(memberType))
	}
	scopes = append(scopes, db.EventTimeScope(time.Now().UnixMilli()))
	scopes = append(scopes, db.DisabledScope(false))
	scopes = append(scopes, db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeSignIn)))
	if showSwitchType != promotion.ShowSwitchType_ShowSwitchTypeAll && showSwitchType != promotion.ShowSwitchType_ShowSwitchTypeUnknown {
		scopes = append(scopes, db.ShowSwitchScope(showSwitchType))
	}

	promotions, _, err := svcCtx.Dao.PromotionDao().ListWithBankType(ctx, []string{bankType}, scopes...)
	if err != nil {
		logx.WithContext(ctx).Errorf("SignInPromotionDao().List error: %v", err)
		return nil, err
	}
	promIds := make([]int64, 0)
	for _, prom := range promotions {
		promIds = append(promIds, prom.Id)
	}
	signInPromotions, _, err := svcCtx.Dao.SignInPromotionDao().List(ctx, db.Where("promotion_id IN (?)", promIds))
	if err != nil {
		logx.WithContext(ctx).Errorf("SignInPromotionDao.List err: %v", err)
		return nil, err
	}

	if len(signInPromotions) > 0 {
		return &signInPromotions[0], nil
	}

	return nil, nil
}

func (l *SignInLogic) RecordOperationLog(in *promotion.SignInRequest, manualSignIn bool, signDays, promotionId int64) {
	actionContent := "参加签到送"
	if manualSignIn {
		actionContent += fmt.Sprintf("-立即签到(%d)", signDays)
	} else {
		actionContent += "-立即开始签到"
	}

	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        map[string]interface{}{},
		Updated:       map[string]interface{}{"活动类型": "签到送", "活动ID": promotionId},
		Action:        opsLog.ActionType_ADD,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "每日签到",
		ActionContent: actionContent,
		RpcApi:        "promotion.SignIn",
		TargetUserId:  in.UserId,
		PassFetch:     true,
	})
}

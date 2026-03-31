package logic

import (
	"context"
	"errors"
	"time"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/utils"
	"gorm.io/gorm"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAvailableSignInPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAvailableSignInPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAvailableSignInPromotionLogic {
	return &GetAvailableSignInPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAvailableSignInPromotionLogic) GetAvailableSignInPromotion(in *promotion.GetAvailableSignInPromotionRequest) (*promotion.GetAvailableSignInPromotionResponse, error) {
	res := &promotion.GetAvailableSignInPromotionResponse{BaseResp: successResp()}
	signInProm, err := getAvailableSignInPromotion(l.ctx, l.svcCtx, in.CompanyId, in.MemberType, in.BankType, in.ShowSwitchType)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if signInProm == nil {
		return res, nil
	}
	res.Promotion = dto.SignInPromotionDto(signInProm)

	record, err := l.svcCtx.Dao.SignInRecordDao().GetByModel(l.ctx, &model.UserSignInRecord{UserID: in.UserId, PromotionID: signInProm.PromotionId})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	//如果上次签到至今过去两天则直接开启新周期
	lastSignTime := time.UnixMilli(record.CreateTime).AddDate(0, 0, int(record.SignDays-1))
	subDay := utils.CalculateTimeDayDifference(lastSignTime.UnixMilli(), time.Now().UnixMilli(), in.Timezone)
	if subDay >= 2 {
		return res, nil
	}
	//如果上一个周期已结束则直接开启新周期
	subDay = utils.CalculateTimeDayDifference(record.CreateTime, time.Now().UnixMilli(), in.Timezone)
	if int32(subDay) >= signInProm.Extra.Data().SignInPeriod {
		return res, nil
	}

	res.SignInDays = int32(record.SignDays)
	res.StartTimestamp = record.CreateTime
	if res.StartTimestamp != 0 {
		res.Day = int32(subDay) + 1
	}
	res.AwardGenerated = int32(record.AwardGenerated)

	return res, nil
}

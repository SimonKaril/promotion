package logic

import (
	"context"
	"time"

	"git.168tzi.com/cash/promotion/utils"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/gorm"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserLuckyWheelStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetUserLuckyWheelStatusLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func (l *GetUserLuckyWheelStatusLogic) GetCtx() context.Context {
	return l.ctx
}

func NewGetUserLuckyWheelStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLuckyWheelStatusLogic {
	return &GetUserLuckyWheelStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserLuckyWheelStatusLogic) GetUserLuckyWheelStatus(in *promotion.GetUserLuckyWheelStatusRequest) (*promotion.GetUserLuckyWheelStatusResponse, error) {
	res := &promotion.GetUserLuckyWheelStatusResponse{BaseResp: successResp()}
	luckyWheel, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if luckyWheel == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	promotionMap := make(map[int64]promotion.PromotionStatus, len(in.UserIds))
	joinTimeMap := make(map[int64]int64)
	if luckyWheel.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		for _, userId := range in.UserIds {
			if in.UserCreateTime[userId] < luckyWheel.Promotion.MemberCreateStart || in.UserCreateTime[userId] > luckyWheel.Promotion.MemberCreateEnd {
				continue
			}
			promotionMap[userId] = promotion.PromotionStatus_PromotionStatusProcessing
			if in.UserCreateTime[userId] > luckyWheel.Promotion.EventStart {
				joinTimeMap[userId] = in.UserCreateTime[userId]
			} else {
				joinTimeMap[userId] = luckyWheel.Promotion.EventStart
			}
		}
	} else if luckyWheel.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		scope := []db.Scopef{
			func(db *gorm.DB) *gorm.DB {
				return db.Where("promotion_id = ?", luckyWheel.PromotionId)
			},
		}
		userJoinRecords, err := l.GetSvcCtx().Dao.UserJoinRecordDao().ListByUserIds(l.GetCtx(), in.UserIds, scope...)
		if err != nil {
			l.Errorf("getUserLuckyWheelStatus failed, err:%v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}
		for _, userJoinRecord := range userJoinRecords {
			joinTimeMap[userJoinRecord.UserId] = userJoinRecord.JoinTime
			if userJoinRecord.JoinTime > 0 && userJoinRecord.QuitTime == 0 { //转盘活动没有完成条件所以不用考虑completeTime
				promotionMap[userJoinRecord.UserId] = promotion.PromotionStatus_PromotionStatusProcessing
			} else if userJoinRecord.QuitTime > 0 { //已退出的要隔天才能参加活动
				day := utils.CalculateTimeDayDifference(userJoinRecord.QuitTime, time.Now().UnixMilli(), "")
				if day <= 0 {
					promotionMap[userJoinRecord.UserId] = promotion.PromotionStatus_PromotionStatusForbiddenJoin
				} else {
					promotionMap[userJoinRecord.UserId] = promotion.PromotionStatus_PromotionStatusCanJoin
				}
			}
		}
		for _, userId := range in.UserIds { //没查询到记录的则表示可加入
			if _, ok := promotionMap[userId]; !ok {
				promotionMap[userId] = promotion.PromotionStatus_PromotionStatusCanJoin
			}
		}
	}
	res.JoinTimeMap = joinTimeMap
	res.PromotionMap = promotionMap
	res.BankTypeList = luckyWheel.Promotion.BankTypeList
	return res, nil
}

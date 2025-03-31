package logic

import (
	"context"
	"time"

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
	res := &promotion.GetUserLuckyWheelStatusResponse{}
	luckyWheel, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if err != nil {
		l.Errorf("getAvailableLuckyWheelPromotion failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	if luckyWheel == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	if luckyWheel.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		prmotionMap := make(map[int64]promotion.PromotionStatus, len(in.UserIds))
		for _, userId := range in.UserIds {
			if in.UserCreateTime[userId] > luckyWheel.Promotion.MemberCreateStart && in.UserCreateTime[userId] < luckyWheel.Promotion.MemberCreateEnd {
				prmotionMap[userId] = promotion.PromotionStatus_PromotionStatusProcessing
			}
		}
		return &promotion.GetUserLuckyWheelStatusResponse{
			BaseResp:     packageBaseResponse(svcErr.Success, svcErr.SuccessTxt),
			PromotionMap: prmotionMap,
		}, nil
	}
	if luckyWheel.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		scope := []db.Scopef{
			func(db *gorm.DB) *gorm.DB {
				return db.Where("promotion_id = ? and join_time != 0 and quit_time = 0 and complete_time = 0", luckyWheel.Promotion.Id)
			},
		}
		userJoinRecords, err := l.GetSvcCtx().Dao.UserJoinRecordDao().ListByUserIds(l.GetCtx(), in.UserIds, scope...)
		if err != nil {
			l.Errorf("getUserLuckyWheelStatus failed, err:%v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}
		prmotionMap := make(map[int64]promotion.PromotionStatus, len(userJoinRecords))
		for _, userJoinRecord := range userJoinRecords {
			prmotionMap[userJoinRecord.UserId] = promotion.PromotionStatus_PromotionStatusProcessing
		}
		return &promotion.GetUserLuckyWheelStatusResponse{
			BaseResp:     packageBaseResponse(svcErr.Success, svcErr.SuccessTxt),
			PromotionMap: prmotionMap,
		}, nil

	}
	res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
	return res, nil
}

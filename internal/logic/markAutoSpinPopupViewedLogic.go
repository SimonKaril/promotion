package logic

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type MarkAutoSpinPopupViewedLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewMarkAutoSpinPopupViewedLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkAutoSpinPopupViewedLogic {
	return &MarkAutoSpinPopupViewedLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *MarkAutoSpinPopupViewedLogic) MarkAutoSpinPopupViewed(in *promotion.MarkAutoSpinPopupViewedRequest) (*promotion.BaseResponse, error) {
	res := successResp()

	data := &model.UserMetaData{
		Key:   GetLuckyWheelPopupKey(in.UserId),
		Value: fmt.Sprintf("%d", in.PromotionId),
	}

	err := l.svcCtx.Dao.UserMetaDataDao().Save(l.ctx, data)
	if err != nil {
		l.Errorf("MarkAutoSpinPopupViewed, Save: %v", err)
		return res, nil
	}

	return res, nil
}

func GetLuckyWheelPopupKey(userId int64) string {
	return fmt.Sprintf("luckywheel:Popup:%d", userId)
}

package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"strconv"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUserAutoSpinBonusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserAutoSpinBonusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserAutoSpinBonusLogic {
	return &GetUserAutoSpinBonusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetUserAutoSpinBonusLogic) GetUserAutoSpinBonus(in *promotion.GetUserAutoSpinBonusRequest) (*promotion.GetUserAutoSpinBonusResponse, error) {
	// todo: add your logic here and delete this line
	res := &promotion.GetUserAutoSpinBonusResponse{BaseResp: successResp()}
	//获取用户最近弹过窗的活动id，从这个活动id往后开始是要计算的活动的id
	metaData, err := l.svcCtx.Dao.UserMetaDataDao().GetLatestByKey(l.ctx, GetLuckyWheelPopupKey(in.UserId))
	if err != nil {
		l.Errorf("GetUserAutoSpinBonusLogic.GetUserMetaData error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	var promoId int64
	if metaData != nil {
		promoId, _ = strconv.ParseInt(metaData.Value, 10, 64)
	}
	data, err := l.svcCtx.Dao.PromotionTransactionDao().GroupUserAutoSpinBonus(l.ctx, in.UserId, promoId)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.AutoSpinBonus = make([]*promotion.AutoSpinBonus, 0, len(data))
	for i, v := range data {
		res.AutoSpinBonus = append(res.AutoSpinBonus, &promotion.AutoSpinBonus{
			Amount:   v.Amount.IntPart(),
			Currency: v.Currency,
		})
		if i == len(data)-1 {
			res.PromotionId = v.PromotionId
		}
	}

	return res, nil
}

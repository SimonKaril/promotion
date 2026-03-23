package logic

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/instrument"
	"github.com/pkg/errors"
	"gorm.io/gorm"
	"time"

	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/jinzhu/copier"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
)

type ChangeUserLotteryTimesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *ChangeUserLotteryTimesLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *ChangeUserLotteryTimesLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewChangeUserLotteryTimesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangeUserLotteryTimesLogic {
	return &ChangeUserLotteryTimesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ChangeUserLotteryTimesLogic) ChangeUserLotteryTimes(in *promotion.ChangeUserLotteryTimesRequest) (*promotion.ChangeUserLotteryTimesResponse, error) {
	res := &promotion.ChangeUserLotteryTimesResponse{BaseResp: successResp()}

	prom, err := GetAvailableLuckyWheelPromotion(l.ctx, l, in.CompanyId, time.Now().UnixMilli())
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if prom == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	record, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(l.ctx, nil, in.UserId, prom.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if record == nil {
		res.BaseResp = packageBaseResponse(svcErr.Success, svcErr.SuccessTxt)
		return res, nil
	}
	var oldRecord model.UserSpinTimesRecord
	_ = copier.Copy(&oldRecord, record)
	switch in.Operation {
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationManual:
		record.ManualGiftTimes += in.Times
		record.ResidueTimes += in.Times
	case promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem:
		record.SystemGiftTimes += in.Times
		record.ResidueTimes += in.Times
	}
	if record.ResidueTimes <= 0 {
		record.ResidueTimes = 0
	}

	lastDetail, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().GetLast(l.ctx, &model.UserSpinTimesRecordDetail{UserId: in.UserId, PromotionId: prom.PromotionId, Currency: in.Currency}, db.DescOrder("id"))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	recordDao := l.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := l.svcCtx.Dao.UserSpinTimesRecordDetailDao()

	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(l.ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			err = recordDao.Save(ctx, record)
			if err != nil {
				return err
			}
			return nil
		},
		func(ctx context.Context) error {
			recordDetail := model.UserSpinTimesRecordDetail{
				UserId:        in.UserId,
				PromotionId:   prom.PromotionId,
				Currency:      in.Currency,
				Times:         in.Times,
				OperationType: int32(in.Operation),
				Extra:         datatypes.NewJSONType(model.UserSpinTimesRecordDetailExtra{Remark: in.Remark}),
			}
			err = detailRecordDao.Save(ctx, &recordDetail)
			if err != nil {
				return err
			}
			return nil
		},
	})
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Times = record.ResidueTimes
	res.UserId = in.UserId

	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        map[string]interface{}{oldRecord.Currency: oldRecord.ResidueTimes, "备注": lastDetail.Extra.Data().Remark},
		Updated:       map[string]interface{}{record.Currency: in.Times, "备注": in.Remark},
		Action:        opsLog.ActionType_UPDATE,
		FirstModule:   opsLog.FirstModule_USER,
		SecondModule:  "会员",
		ActionContent: "修改抽奖次数",
		RpcApi:        "promotion.ChangeUserLotteryTimes",
		TargetUserId:  in.UserId,
		PassFetch:     true,
	})

	return res, nil
}

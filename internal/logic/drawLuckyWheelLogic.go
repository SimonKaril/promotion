package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	kafkaPlugin "git.168tzi.com/cash/common/plugin/mq/kafka"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
)

type DrawLuckyWheelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDrawLuckyWheelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DrawLuckyWheelLogic {
	return &DrawLuckyWheelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DrawLuckyWheelLogic) DrawLuckyWheel(in *promotion.DrawLuckyWheelRequest) (*promotion.DrawLuckyWheelResponse, error) {
	if in.PromotionId <= 0 || in.PromotionReferId <= 0 || in.UserId <= 0 {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}

	// 加锁
	lock := l.svcCtx.RDLSource.DrawLuckyWheelDL(in.UserId, in.PromotionId, in.Currency)
	awarded, err := lock.AcquireCtx(l.ctx)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("Withdraw WalletListDL err: %+v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorRedis, svcErr.ErrorRedisTxt)}, nil
	} else if !awarded {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorTryAgain, svcErr.ErrorTryAgainTxt)}, nil
	} else {
		defer func(lock *redis.RedisLock, ctx context.Context) {
			_, err := lock.ReleaseCtx(l.ctx)
			if err != nil {
				logx.WithContext(l.ctx).Errorf("Withdraw DrawLuckyWheelDL release err: %+v", err)
			}
		}(lock, l.ctx)
	}
	// 1. 判断是否还有抽奖机会
	res, record := l.isDrawAvailable(in)
	if res != nil {
		return res, nil
	}

	// 获取该currency的conditionId和conditionCurrencyId
	prom, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, in.PromotionId)
	if err != nil {
		l.Errorf("LuckyWheelPromotionDao.GetByPromotionId, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	var conditionId int64
	for _, con := range prom.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == in.Currency {
			conditionId = con.Id
			break
		}
	}
	transactionId := ""
	var prize *model.LuckyWheelPrize
	for {
		// todo: 可走缓存, 走缓存活动及奖品可一起获取
		// 2. 获取奖品列表
		prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByModel(l.ctx, &model.LuckyWheelPrize{
			PromotionReferId: in.PromotionReferId,
			Currency:         in.Currency,
		})
		if err != nil {
			l.Errorf("get lucky wheel prize failed, err: %v", err)
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
		}

		if len(prizes) == 0 {
			l.Infof("no prize record, referId: %d", in.PromotionReferId)
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt)}, nil
		}
		// 3. 抽奖并判断是否中奖, 中奖则返回奖品信息, 否则返回未中奖
		prize = instrument.Spin(&prizes)
		if prize == nil {
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorAllPrizeIsDisbursement, svcErr.ErrorAllPrizeIsDisbursementTxt)}, nil
		}

		// 4. 事务操作, 确认奖励是否足够，记录用户抽奖记录, 记录奖励金
		companyBasicInfo, err := system.NewSystemClient(l.svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(l.ctx, &system.GetCompanyBasicInfoRequest{CompanyId: prom.Promotion.CompanyId})
		if err != nil {
			l.Errorf("get company basic info failed, err: %v", err)
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
		}
		if companyBasicInfo.BaseResp.Code != svcErr.Success {
			l.Errorf("get company basic info failed, err: %v", companyBasicInfo.BaseResp)
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
		}

		timezone := "UTC"
		orderPrefix := ""
		if companyBasicInfo.CompanyBasicInfo != nil {
			timezone = companyBasicInfo.CompanyBasicInfo.Timezone
			orderPrefix = companyBasicInfo.CompanyBasicInfo.OrderPrefix
		}
		newUniqueKey := idMaker.GenerateOrderIdNumberWithPrefix(orderPrefix, timezone)
		transactionId = instrument.GetLuckyWheelPromotionTransactionId(in.UserId, in.PromotionId, prize.Id)
		awarded, err = l.svcCtx.Dao.LuckWheelPrizeDao().AwardPrize(l.ctx, in.UserId, in.PromotionId, prize.Id, conditionId, prom.Promotion.CompanyId, transactionId, newUniqueKey, in.Currency, in.Timezone)
		if err != nil {
			return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
		}
		// 如果剩余奖励不足则表示未中奖，不发放奖励金, 重新Spin
		if !awarded {
			continue
		}
		break
	}

	// 5. 通过kafka通知发放奖励金
	msg := mq.PromotionDisbursementSync{
		TransactionId: transactionId,
	}
	data, _ := json.Marshal(msg)
	err = l.svcCtx.Kafka.Publish(mq.TopicLuckyWheelDisbursement, &broker.Message{
		Body: data,
		Header: map[string]string{
			kafkaPlugin.ShardKey: strconv.FormatInt(in.UserId, 10),
		},
	})
	if err != nil {
		l.Errorf("publish mq publish err(%+v)", err)
	}

	go instrument.RecordOperationLog(l.ctx, l.svcCtx, instrument.RecordLogContext{
		Origin:        map[string]interface{}{"抽奖次数": fmt.Sprintf("%s:%d", record.Currency, record.ResidueTimes), "奖项ID": 0},
		Updated:       map[string]interface{}{"抽奖次数": fmt.Sprintf("%s:%d", record.Currency, record.ResidueTimes-1), "奖项": fmt.Sprintf("%d:%s-%d", prize.Id, prize.Currency, prize.AmountAwarded)},
		Action:        opsLog.ActionType_ADD,
		FirstModule:   opsLog.FirstModule_PROMOTION,
		SecondModule:  "会员",
		ActionContent: "会员转转盘",
		RpcApi:        "promotion.DrawLuckyWheel",
		TargetUserId:  in.UserId,
		PassFetch:     true,
	})

	return &promotion.DrawLuckyWheelResponse{
		BaseResp: successResp(),
		Prize:    dto.LuckWheelPrizeDto(prize),
	}, nil
}

func (l *DrawLuckyWheelLogic) isDrawAvailable(in *promotion.DrawLuckyWheelRequest) (*promotion.DrawLuckyWheelResponse, *model.UserSpinTimesRecord) {

	isDraw, limited, record, err := l.isDrawPermitted(l.ctx, in.UserId, in.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		l.Errorf("check draw chance failed, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	if !isDraw {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoChance, svcErr.ErrorNoChanceTxt)}, nil
	}

	switch limited {
	case promEnum.LimitedAwardDaily:
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorUserIsLimitedAwardDaily, svcErr.ErrorUserIsLimitedAwardDailyTxt)}, nil
	case promEnum.LimitedAwardWeekly:
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorUserIsLimitedAwardWeekly, svcErr.ErrorUserIsLimitedAwardWeeklyTxt)}, nil
	case promEnum.LimitedAwardMonthly:
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorUserIsLimitedAwardMonthly, svcErr.ErrorUserIsLimitedAwardMonthlyTxt)}, nil
	}

	return nil, record
}

func (l *DrawLuckyWheelLogic) isDrawPermitted(ctx context.Context, userId, promotionId int64, currency, timezone string) (isDraw bool, limited int, record *model.UserSpinTimesRecord, err error) {
	// 获取用户抽奖次数
	isDraw = false
	limited = promEnum.LimitedAwardUnknown
	err = nil
	record, err = l.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(l.ctx, nil, userId, promotionId, currency, timezone)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = nil
			return
		}
	}

	if record.ResidueTimes < 1 {
		return
	}

	isDraw = true
	prom, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotionId)
	if err != nil {
		l.Errorf("get promotion failed, err: %v", err)
		return
	}

	data := model.LuckyWheelConditionExtra{}
	for _, con := range prom.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == currency {
			data = d
			break
		}
	}
	isDraw = true
	//检查是否开启限制中奖
	if !data.LimitedAward {
		return
	}

	var permitted bool
	if data.MonthlyTimesLimit > 0 {
		start, end := GetStartAndEndOfDaysByTimezone(timezone, 30, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.MonthlyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardMonthly
			return
		}
	}
	if data.WeeklyTimesLimit > 0 {
		start, end := GetStartAndEndOfDaysByTimezone(timezone, 7, &prom.Promotion)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.WeeklyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardWeekly
			return
		}
	}
	if data.DailyTimesLimit > 0 {
		start, end := GetStartAndEndOfDaysByTimezone(timezone, 1, nil)
		permitted, err = l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.DailyTimesLimit)
		if permitted {
			limited = promEnum.LimitedAwardDaily
			return
		}
	}

	return
}

func (l *DrawLuckyWheelLogic) isDrawPermittedByLimitAward(ctx context.Context, userId, promotionId int64, currency string, start, end int64, limit int32) (bool, error) {
	where := model.UserSpinTimesRecordDetail{
		UserId:        userId,
		PromotionId:   promotionId,
		Currency:      currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
	}
	spinsTimes, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().Count(ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Errorf("get user spins today failed, err: %v", err)
		return false, err
	}

	if int32(spinsTimes) < limit {
		return false, nil
	}

	return true, nil
}

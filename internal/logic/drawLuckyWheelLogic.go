package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"gorm.io/gorm"
	"time"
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
	lock := l.svcCtx.RDLSource.DrawLuckyWheelDL(in.UserId, in.PromotionId)
	awarded, err := lock.AcquireCtx(l.ctx)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("Withdraw WalletListDL err: %+v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorRedis, svcErr.ErrorRedisTxt)}, nil
	} else if !awarded {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorTryAgain, svcErr.ErrorTryAgainTxt)}, nil
	} else {
		defer func(lock *redis.RedisLock, ctx context.Context) {
			_, err := lock.ReleaseCtx(context.WithoutCancel(l.ctx))
			if err != nil {
				logx.WithContext(l.ctx).Errorf("Withdraw DrawLuckyWheelDL release err: %+v", err)
			}
		}(lock, l.ctx)
	}

	// 1. 判断是否还有抽奖机会
	isDraw, currency, err := l.isDrawPermitted(l.ctx, in.UserId, in.PromotionId, in.Currency, in.Timezone)
	if err != nil {
		l.Errorf("check draw chance failed, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if !isDraw {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoChance, svcErr.ErrorNoChanceTxt)}, nil
	}

	// todo: 可走缓存, 走缓存活动及奖品可一起获取
	// 2. 获取奖品列表
	prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByPromotionReferId(l.ctx, in.PromotionReferId)
	if err != nil {
		l.Errorf("get lucky wheel prize failed, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if len(prizes) == 0 {
		l.Infof("no prize record, referId: %d", in.PromotionReferId)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt)}, nil
	}

	// 3. 抽奖并判断是否中奖, 中奖则返回奖品信息, 否则返回未中奖
	prize := l.spin(prizes)
	if prize == nil {
		return &promotion.DrawLuckyWheelResponse{BaseResp: successResp()}, nil
	}
	// 获取该currency的conditionId和conditionCurrencyId
	promo, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(l.ctx, in.PromotionId)
	if err != nil {
		l.Errorf("LuckyWheelPromotionDao.GetByPromotionId, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}
	var conditionId int64
	for _, con := range promo.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == currency {
			conditionId = con.Id
			break
		}
	}

	// 4. 事务操作, 确认奖励是否足够，记录用户抽奖记录, 记录奖励金
	transactionId := getLuckWheelTransactionId(in.UserId, in.PromotionId, prize.Id)
	awarded, err = l.svcCtx.Dao.LuckWheelPrizeDao().AwardPrize(l.ctx, in.UserId, in.PromotionId, prize.Id, conditionId, transactionId, currency, in.Timezone)
	if err != nil {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	// 如果剩余奖励不足或者奖励奖励金为0则表示未中奖，不发放奖励金
	if !awarded || prize.Bonus == 0 {
		return &promotion.DrawLuckyWheelResponse{BaseResp: successResp()}, nil
	}

	// 5. 通过kafka通知发放奖励金
	msg := subscriber.PromotionDisbursementSync{
		TransactionId: transactionId,
	}

	data, _ := json.Marshal(msg)
	err = l.svcCtx.Kafka.Publish(subscriber.TopicLuckyWheelDisbursement, &broker.Message{
		Body: data,
	})
	if err != nil {
		l.Errorf("publish mq publish err(%+v)", err)
	}

	return &promotion.DrawLuckyWheelResponse{
		BaseResp: successResp(),
		Prize:    dto.LuckWheelPrizeDto(prize),
	}, nil
}

func (l *DrawLuckyWheelLogic) spin(prizes []model.LuckyWheelPrize) *model.LuckyWheelPrize {
	random := int32(utils.GetRandomNumber(0, promEnum.SumLuckyWheelPrizeProbability))
	var cumulative int32
	for _, prize := range prizes {
		cumulative += prize.Probability
		if random < cumulative {
			return &prize
		}
	}

	return nil
}

func (l *DrawLuckyWheelLogic) isDrawPermitted(ctx context.Context, userId, promotionId int64, currency, timezone string) (bool, string, error) {
	// 获取用户抽奖次数
	record, err := l.svcCtx.Dao.UserSpinTimesRecordDao().GetByModel(ctx, &model.UserSpinTimesRecord{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	}, db.DescOrder("id"))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, "", nil
		}
		return false, "", err
	}
	if record.ResidueTimes < 1 {
		return false, "", nil
	}

	promo, err := l.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotionId)
	if err != nil {
		l.Errorf("get promotion failed, err: %v", err)
		return false, currency, err
	}

	data := model.LuckyWheelConditionExtra{}
	for _, con := range promo.LuckyWheelConditionList {
		if d := con.Extra.Data(); d.Currency == currency {
			data = d
			break
		}
	}

	//检查是否开启限制中奖
	if !data.LimitedAward {
		return true, currency, nil
	}

	if data.DailyTimesLimit > 0 {
		start, end := instrument.GetStartAndEndOfTodayByTimezone(timezone)
		permitted, err := l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.DailyTimesLimit)
		return permitted, currency, err
	}

	if data.WeeklyTimesLimit > 0 {
		start, end := GetStartAndEndOfDaysByTimezone(timezone, 7, &promo.Promotion)
		permitted, err := l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.DailyTimesLimit)
		return permitted, currency, err
	}

	if data.MonthlyTimesLimit > 0 {
		start, end := GetStartAndEndOfDaysByTimezone(timezone, 7, &promo.Promotion)
		permitted, err := l.isDrawPermittedByLimitAward(ctx, userId, promotionId, currency, start, end, data.DailyTimesLimit)
		return permitted, currency, err
	}

	return true, currency, nil
}

func (l *DrawLuckyWheelLogic) isDrawPermittedByLimitAward(ctx context.Context, userId, promotionId int64, currency string, start, end int64, limit int32) (bool, error) {
	where := model.UserSpinTimesRecordDetail{
		UserId:        userId,
		PromotionId:   promotionId,
		Currency:      currency,
		OperationType: int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationLottery),
	}
	spinsToday, err := l.svcCtx.Dao.UserSpinTimesRecordDetailDao().Count(ctx, &where, db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Errorf("get user spins today failed, err: %v", err)
		return false, err
	}

	if int32(spinsToday) >= limit {
		return false, nil
	}

	return true, nil
}

func getLuckWheelTransactionId(userId, promotionId, prizeId int64) string {
	microSec := time.Now().UnixNano() / 1e3
	// 生成唯一的transactionId
	// 格式 currentTime[userId-promotionId-prizeId]
	return fmt.Sprintf("%d[%d-%d-%d]", microSec, userId, promotionId, prizeId)
}

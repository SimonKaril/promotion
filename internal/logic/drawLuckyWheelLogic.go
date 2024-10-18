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
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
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
	isDraw, currency, err := l.isDrawPermitted(l.ctx, in.UserId, in.PromotionId, in.GrantedSpins, in.Timezone)
	if err != nil {
		l.Logger.Errorf("check draw chance failed, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if !isDraw {
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoChance, svcErr.ErrorNoChanceTxt)}, nil
	}

	// todo: 可走缓存, 走缓存活动及奖品可一起获取
	// 2. 获取奖品列表
	prizes, err := l.svcCtx.Dao.LuckWheelPrizeDao().GetByPromotionReferId(l.ctx, in.PromotionReferId)
	if err != nil {
		l.Logger.Errorf("get lucky wheel prize failed, err: %v", err)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	if len(prizes) == 0 {
		l.Logger.Infof("no prize record, referId: %d", in.PromotionReferId)
		return &promotion.DrawLuckyWheelResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt)}, nil
	}

	// 3. 抽奖并判断是否中奖, 中奖则返回奖品信息, 否则返回未中奖
	prize := l.spin(prizes)
	if prize == nil {
		return &promotion.DrawLuckyWheelResponse{BaseResp: successResp()}, nil
	}

	// 4. 事务操作, 确认奖励是否足够，记录用户抽奖记录, 记录奖励金
	transactionId := getLuckWheelTransactionId(in.UserId, in.PromotionId, prize.Id)
	awarded, err = l.svcCtx.Dao.LuckWheelPrizeDao().AwardPrize(l.ctx, in.UserId, in.PromotionId, prize.Id, transactionId, currency)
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
		l.Logger.Errorf("publish mq publish err(%+v)", err)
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

func (l *DrawLuckyWheelLogic) isDrawPermitted(ctx context.Context, userId, promotionId int64, grantedSpins int32, timezone string) (bool, string, error) {
	// 获取用户抽奖次数
	var currency string
	totalSpins, err := l.svcCtx.Dao.UserSpinsDao().Count(ctx, db.UserIdScope(userId), db.PromotionIdScope(promotionId))
	if err != nil {
		l.Logger.Errorf("get user spins failed, err: %v", err)
		return false, currency, err
	}
	promo, err := l.svcCtx.Dao.PromotionDao().Get(ctx, promotionId)
	if err != nil {
		l.Logger.Errorf("get promotion failed, err: %v", err)
		return false, currency, err
	}
	currency = promo.CurrencyCode[0]

	start, end := GetStartAndEndOfTodayByTimezone(timezone)
	spinsToday, err := l.svcCtx.Dao.UserSpinsDao().Count(ctx, db.UserIdScope(userId), db.PromotionIdScope(promotionId), db.CreateTimeBetweenScope(start, end))
	if err != nil {
		l.Logger.Errorf("get user spins today failed, err: %v", err)
		return false, currency, err
	}

	// 没有每日限制则只判断总次数
	limitMap := promo.GetDailyPromotionLimitMap()

	if limitMap == nil || len(limitMap) == 0 { // 没有每日限制
		return int32(totalSpins) < grantedSpins, currency, nil
	}
	if limitMap[currency] == 0 { // 没有每日限制
		return int32(totalSpins) < grantedSpins, currency, nil
	} else {
		return int32(totalSpins) < grantedSpins && spinsToday < limitMap[currency], currency, nil
	}

}

func getLuckWheelTransactionId(userId, promotionId, prizeId int64) string {
	microSec := time.Now().UnixNano() / 1e3
	// 生成唯一的transactionId
	// 格式 currentTime[userId-promotionId-prizeId]
	return fmt.Sprintf("%d[%d-%d-%d]", microSec, userId, promotionId, prizeId)
}

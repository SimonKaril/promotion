package subscriber

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/cache"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

type WalletAmountFlowUpdateNotify struct {
	UserId         int64  `gorm:"column:user_id;not null;comment:用户id" json:"user_id"`                           // 用户id
	Currency       string `gorm:"column:currency;not null;comment:币种" json:"currency"`                           // 币种key
	SettlementTime int64  `gorm:"column:settlement_time;not null;default:0;comment:结算时间" json:"settlement_time"` // 结算时间
}

func (p *MQSubHandler) WalletAmountFlowUpdateHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	var receiveData WalletAmountFlowUpdateNotify
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("Promotion WalletAmountFlowUpdateHandler json parse err(%+v), message: %s", err, string(event.Message().Body))
		return nil
	}

	logx.WithContext(ctx).Infof("Promotion WalletAmountFlowUpdateHandler receives bet userId:%d currency:%s SettlementTime:%d", receiveData.UserId, receiveData.Currency, receiveData.SettlementTime)

	if len(receiveData.Currency) == 0 || receiveData.UserId == 0 || receiveData.SettlementTime == 0 {
		return nil
	}

	// 入队后拿到队列大小：达到 InviteBatchSize 阈值时立刻唤醒 scheduler，
	// 避免高 QPS 场景下队列堆积到下一次 5 分钟 cron tick 才被处理。
	// 仅当 user 命中当前活跃 invite 活动时才入队，避免无关 user 把队列撑大。
	size, cErr := p.collectInviteUserIdIfEligible(ctx, receiveData.UserId)
	if cErr != nil {
		logx.WithContext(ctx).Errorf("collectInviteUserIdIfEligible userId(%d) err(%+v)", receiveData.UserId, cErr)
	} else if size >= int64(cache.InviteBatchSize) {
		p.svcCtx.TryWakeInvitePromotion()
	}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.LuckyWheelPromotionWorkflowTaskQueue,
			ID:        workflows.GetLuckyWheelPromotionWorkflowId(receiveData.UserId, receiveData.SettlementTime*1000, receiveData.Currency),
		},
		workflows.LuckyWheelPromotionWorkflow,
		receiveData.Currency,
		receiveData.UserId,
		receiveData.SettlementTime*1000,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionWorkflow err(%+v)", err)
		return
	}

	return nil
}

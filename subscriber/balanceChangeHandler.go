package subscriber

import (
	"context"
	"encoding/json"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

func (p *MQSubHandler) BalanceChangeHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	// 使用 mqMsg 的 cash.topic.finance.balance-change-notify 主题
	var syncData mqMsg.FinanceBalanceChangeSync
	if err = json.Unmarshal(event.Message().Body, &syncData); err != nil {
		logx.WithContext(ctx).Errorf("Promotion BalanceChangeHandler json parse err(%+v), message: %s", err, string(event.Message().Body))
		return nil
	}

	receiveData := syncData.Info
	createTime := time.Now().UnixMilli()

	logx.WithContext(ctx).Infof("Promotion BalanceChangeHandler receives userId:%d currency:%s", receiveData.UserId, receiveData.Currency)

	if len(receiveData.Currency) == 0 || receiveData.UserId == 0 {
		return nil
	}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.LuckyWheelPromotionWorkflowTaskQueue,
			ID:        workflows.GetLuckyWheelPromotionWorkflowId(receiveData.UserId, createTime, receiveData.Currency),
		},
		workflows.LuckyWheelPromotionWorkflow,
		receiveData.Currency,
		receiveData.UserId,
		createTime,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionWorkflow err(%+v)", err)
		return
	}

	return nil
}

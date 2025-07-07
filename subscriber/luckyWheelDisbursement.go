package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

func (p *MQSubHandler) LuckyWheelDisbursementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(mq.TopicLuckyWheelDisbursement, mq.TopicLuckyWheelDisbursementDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData mq.PromotionDisbursementSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	logx.WithContext(ctx).Infof("LuckyWheelDisbursementHandler receive promotion disbursement(%+v)", receiveData)

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.LuckyWheelPromotionDisbursementWorkflowTaskQueue,
			ID:        workflows.GetLuckyWheelPromotionDisbursementWorkflowId(receiveData.UserId, receiveData.TransactionId),
		},
		workflows.LuckyWheelPromotionDisbursementWorkflow,
		workflows.PromotionDisbursement{
			TransactionId: receiveData.TransactionId,
			UserId:        receiveData.UserId,
		})
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionDisbursementWorkflow err(%+v)", err)
		return
	}

	return nil
}

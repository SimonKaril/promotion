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

func (p *MQSubHandler) SignInDisbursementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(mq.TopicSignInDisbursement, mq.TopicSignInDisbursementDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData mq.SignInDisbursementSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	reward := receiveData.Reward
	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.SignInPromotionDisbursementWorkflowTaskQueue,
			ID:        workflows.GetSignInPromotionDisbursementWorkflowId(receiveData.Reward.UserID, receiveData.Reward.ID),
		},
		workflows.SignInPromotionDisbursementWorkflow,
		reward,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionDisbursementWorkflow err(%+v)", err)
		return
	}

	return nil
}

package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

func (p *MQSubHandler) LuckyWheelDisbursementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(TopicLuckyWheelDisbursement, TopicLuckyWheelDisbursementDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData PromotionDisbursementSync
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

	txn, err := p.svcCtx.Dao.PromotionTransactionDao().Get(ctx, receiveData.TransactionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion transaction err(%+v)", err)
		return
	}

	luckyWheelPromotion, err := p.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, txn.PromotionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion err(%+v)", err)
		return
	}

	var reward *model.LuckyWheelPrize
	for _, prize := range luckyWheelPromotion.LuckyWheelPrizeList {
		if prize.Id == txn.ConditionCurrencyId {
			reward = &prize
			break
		}
	}
	if reward == nil {
		logx.WithContext(ctx).Errorf("lucky wheel prize not found (%+v)", txn)
		return
	}

	return p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
		PromTransaction:            txn,
		Currency:                   reward.Currency,
		UserId:                     txn.UserId,
		CompanyId:                  txn.CompanyId,
		PromotionAmount:            txn.Amount,
		PromotionRequireAmountFlow: txn.Amount.Mul(reward.PromotionRequireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeLuckyWheel),
		Promotion:                  &luckyWheelPromotion.Promotion,
	})
}

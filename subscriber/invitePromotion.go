package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

func (p *MQSubHandler) InvitePromotionHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	defer func() {
		if err != nil {
			logx.WithContext(ctx).WithContext(ctx).Errorf("InvitePromotionHandler err(%+v)", err)
			go func() {
				p.retry(TopicInvitePromotion, TopicInvitePromotionDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	return p.processUserRegistration(ctx, event)
}

func (p *MQSubHandler) InvitePromotionDisbursementHandler(event broker.Event) (err error) {

	defer func() {
		if err != nil {
			go func() {
				p.retry(TopicInviteDisbursement, TopicInviteDisbursementDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	var receiveData mq.PromotionDisbursementSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.InvitePromotionDisbursementWorkflowTaskQueue,
			ID:        workflows.GetInvitePromotionDisbursementWorkflowId(receiveData.UserId, receiveData.TransactionId),
		},
		workflows.InvitePromotionDisbursementWorkflow,
		workflows.PromotionDisbursement{
			TransactionId: receiveData.TransactionId,
			UserId:        receiveData.UserId,
		})
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start InvitePromotionDisbursementWorkflow err(%+v)", err)
		return
	}

	return nil
}

func (p *MQSubHandler) findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion *model.InvitePromotion, conditionId, conditonCurrencyId int64) (*decimal.Decimal, string) {
	var cond *model.InvitePromotionCondition
	var currency string
	for _, condition := range invitePromotion.InvitationPromotionConditionList {
		if condition.Id == conditionId {
			cond = &condition
			break
		}
	}
	if cond == nil {
		return nil, currency
	}
	for _, currencyInfo := range cond.CurrencyAmountInfoList {
		if currencyInfo.Id == conditonCurrencyId {
			currency = currencyInfo.Currency
			break
		}
	}

	return &cond.PromotionRequireAmountFlowMultiplier, currency
}

func (p *MQSubHandler) processUserRegistration(ctx context.Context, event broker.Event) (err error) {
	var receiveData mqMsg.UserRegisterSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	logx.WithContext(ctx).Infof("InvitePromotionHandler receive user register(%+v)", receiveData)

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.InvitePromotionWorkflowTaskQueue,
			ID:        workflows.GetInvitePromotionRegisterWorkflowId(receiveData.UserId),
		},
		workflows.InvitePromotionWorkflow, receiveData.UserId,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start InvitePromotionWorkflow err(%+v)", err)
		return
	}

	return nil
}

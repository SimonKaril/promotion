package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/pkg/errors"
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

	var receiveData PromotionDisbursementSync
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

	logx.WithContext(ctx).Infof("InvitePromotionDisbursementHandler receive promotion disbursement(%+v)", receiveData)

	txn, err := p.svcCtx.Dao.PromotionTransactionDao().Get(ctx, receiveData.TransactionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion transaction err(%+v)", err)
		return
	}

	//invitePromotion, err := p.svcCtx.Dao.UserInvitePromotionDao().GetByPromotionId(ctx, txn.PromotionId)
	//if err != nil {
	//	logx.WithContext(ctx).Errorf("get promotion err(%+v)", err)
	//	return
	//}
	invitePromotion := txn.Extra.Data().InvitePromotionSnapshot
	if invitePromotion == nil {
		logx.WithContext(ctx).Errorf("get promotion err(%+v)", errors.New("invite promotion is nil"))
		return
	}

	var (
		userId                      int64
		currency                    string
		amount                      decimal.Decimal
		requireAmountFlowMultiplier *decimal.Decimal
	)

	userId = txn.UserId
	amount = txn.Amount

	// receivedData中的userId为邀请人id
	// 如果promotion transaction的userId是邀请人id，则是邀请人奖励, 否则是被邀请人奖励\
	// 邀请人奖励流水倍数在InvitationPromotionCondition， 被邀请人奖励流水倍数在InviteePromotionCondition
	if userId == receiveData.UserId {
		requireAmountFlowMultiplier, currency = p.findInviterRequireAmountFlowMultiplierAndCurrency(invitePromotion, txn.ConditionId, txn.ConditionCurrencyId)
	} else {
		promCustom := invitePromotion.InvitePromotionCustom
		requireAmountFlowMultiplier = &promCustom.PromotionRequireAmountFlowMultiplier
		for _, currencyInfo := range promCustom.CurrencyAmountInfoList {
			if currencyInfo.Id == txn.ConditionCurrencyId {
				currency = currencyInfo.Currency
				break
			}
		}
	}

	if requireAmountFlowMultiplier == nil || currency == "" {
		logx.WithContext(ctx).Errorf("requireAmountFlowMultiplier currency is undefined promotion(%+v) transaction (%+v)", invitePromotion, txn)
		return
	}

	return p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
		PromTransaction:            txn,
		CompanyId:                  txn.CompanyId,
		Currency:                   currency,
		UserId:                     userId,
		PromotionAmount:            amount,
		PromotionRequireAmountFlow: amount.Mul(*requireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeInvite),
		Promotion:                  &invitePromotion.Promotion,
	})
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

	userClient := users.NewUsersClient(p.svcCtx.UsersCli.Conn())
	inviteResp, err := userClient.GetUserInvitationDetail(ctx, &users.GetUserInvitationDetailRequest{UserId: receiveData.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user invitation detail err(%+v)", err)
		return err
	}
	if inviteResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user invitation detail err(%+v)", inviteResp.BaseResp)
		return errors.Errorf("get user invitation detail err(%+v)", inviteResp.BaseResp)
	}

	// 该活动只开放给会员
	if inviteResp.UserInfo.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	// 没有邀请人不参加活动
	if inviteResp.InvitationInfo.InviterId == 0 {
		return nil
	}

	// 获取邀请人信息
	inviterInfo, err := userClient.GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: inviteResp.InvitationInfo.InviterId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if inviterInfo.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", inviteResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", inviteResp.BaseResp)
	}

	// 该活动只开放给会员邀请会员
	if inviterInfo.User.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	// 判断邀请人是直属会员还是代理会员
	var inviterUserType int32
	if inviterInfo.User.AgentId == inviterInfo.User.CompanyId {
		inviterUserType = promEnum.DirectMember
	} else {
		inviterUserType = promEnum.AgentMember
	}

	// 获取覆盖被邀请人注册时间的所有邀请送活动
	scopes := []db.Scopef{
		db.PromotionCompanyScope(inviteResp.UserInfo.CompanyId),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
		db.EventTimeScope(inviteResp.UserInfo.CreateTime),
		db.DisabledScope(false),
	}
	promotionScope := db.PromotionFilterScope(scopes...)
	proms, _, err := p.svcCtx.Dao.UserInvitePromotionDao().List(ctx, promotionScope)
	if err != nil {
		return err
	}
	if len(proms) == 0 {
		return nil
	}

	// 过滤邀请人用户类型符合的活动
	isUserTypeApplicable := false
	for _, prom := range proms {
		if utils.SliceHas(prom.InvitePromotionCustom.ApplicableUserTypes, inviterUserType) {
			isUserTypeApplicable = true
			break
		}
	}
	if !isUserTypeApplicable {
		return nil
	}

	// 符合所有条件后保存邀请人邀请记录
	stats := &model.UserInvitationStat{
		InviteeId:           inviteResp.InvitationInfo.UserId,
		InviterId:           inviteResp.InvitationInfo.InviterId,
		CompanyId:           inviteResp.UserInfo.CompanyId,
		InviteeRegisterTime: inviteResp.UserInfo.CreateTime,
		InviterUserType:     inviterUserType,
		Disbursed:           false,
		AgentId:             inviteResp.UserInfo.AgentId,
	}
	_, err = p.svcCtx.Dao.UserInvitationStatsDao().Create(ctx, stats)
	if err != nil {
		if !utils.IsDuplicateKeyError(err) {
			return err
		}
	}

	return nil
}

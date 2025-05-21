package subscriber

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

// RegisterPromotionHandler 流程中设计到的增改操作，需要做到幂等，后续优化需要考虑分布式一致性
func (p *MQSubHandler) RegisterPromotionHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(TopicRegisterPromotion, TopicRegisterPromotionDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData mqMsg.UserRegisterSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.RegisterPromotionWorkflowTaskQueue,
			ID:        workflows.GetRegisterPromotionWorkflowId(receiveData.UserId, time.Now().UnixMilli()),
		},
		workflows.RegisterPromotionWorkflow,
		receiveData.UserId,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start RegisterPromotionWorkflow err(%+v)", err)
		return
	}

	return nil

	logx.WithContext(ctx).Infof("RegisterPromotionHandler receive user register(%+v)", receiveData)

	resp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: receiveData.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if resp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", resp.BaseResp)
		return errors.Errorf("get user info err(%+v)", resp.BaseResp)
	}

	user := resp.User

	// 活动只送会员
	if user.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	proms, _, err := p.svcCtx.Dao.RegisterPromotionDao().List(ctx, db.PromotionFilterScope(
		db.EventTimeScope(user.CreateTime),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeRegister)),
		db.PromotionCompanyScope(user.CompanyId),
		db.DisabledScope(false),
	))
	if err != nil {
		logx.WithContext(ctx).Errorf("list registerPromotion err(%+v)", err)
		return err
	} else if len(proms) == 0 {
		logx.WithContext(ctx).Infof("not matching register promotion for user:(%+v)", user.Id)
		return nil
	}

	// 注册送优惠原则上允许公司同一时间配置一个注册送活动
	for _, prom := range proms {
		err = p.registerPromotion(ctx, user, &prom)
		if err != nil {
			logx.WithContext(ctx).Errorf("register promotion err(%+v)", err)
			return err
		}
	}

	return nil
}

func (p *MQSubHandler) registerPromotion(ctx context.Context, user *users.User, prom *model.RegisterPromotion) error {
	for _, condition := range prom.RegisterPromotionConditionList {
		if !(user.CreateTime >= condition.MemberCreateStart && user.CreateTime < condition.MemberCreateEnd) {
			continue
		}
		for _, currencyInfo := range condition.CurrencyAmountInfoList {
			promAmount := currencyInfo.PromotionStable
			// 不能超过当日优惠最大限
			//if prom.Promotion.DailyPromotionLimit > 0 {
			//	sum, err := p.sumPromotionDailyAmount(ctx, user.CreateTime, prom.PromotionId)
			//	if err != nil {
			//		return err
			//	}
			//	if sum.Add(promAmount).GreaterThan(decimal.NewFromInt(prom.Promotion.DailyPromotionLimit)) {
			//		logx.WithContext(ctx).Infof("Exceed the daily promotion limit, userId: %v, registerPromotionId: %v", user.Id, prom.Id)
			//		continue
			//	}
			//}

			promTrans := &model.PromotionTransaction{
				TransactionId:       fmt.Sprintf("%d[%d][%s]", user.CreateTime, user.Id, currencyInfo.Currency),
				PromotionId:         prom.Promotion.Id,
				ConditionId:         condition.Id,
				ConditionCurrencyId: currencyInfo.Id,
				UserId:              user.Id,
				Amount:              promAmount,
				Currency:            currencyInfo.Currency,
				CreateTime:          user.CreateTime,
				CompanyId:           user.CompanyId,
				Key:                 int32(promotion.PromotionType_PromotionTypeRegister),
			}

			err := p.svcCtx.Dao.PromotionTransactionDao().Create(ctx, promTrans)
			if err != nil && !utils.IsDuplicateKeyError(err) {
				logx.WithContext(ctx).Errorf("registerPromotion SavePromotionTransaction err(%+v)", err)
				return err
			}
			logx.WithContext(ctx).Infof("registerPromotion SavePromotionTransaction succeed, transactionId: %v", promTrans.TransactionId)
			err = p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
				PromTransaction:            promTrans,
				UserId:                     user.Id,
				CompanyId:                  user.CompanyId,
				PromotionAmount:            promAmount,
				PromotionRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
				PromotionType:              int32(promotion.PromotionType_PromotionTypeRegister),
				Promotion:                  &prom.Promotion,
				Currency:                   currencyInfo.Currency,
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

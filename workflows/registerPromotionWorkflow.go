package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	RegisterPromotionWorkflowTaskQueue = "register-promotion-workflow"
)

func RegisterPromotionWorkflow(ctx workflow.Context, userId int64) (string, error) {
	retryPolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        600 * time.Second,
		MaximumAttempts:        10,
		NonRetryableErrorTypes: []string{},
	}

	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
	}

	ctx = workflow.WithActivityOptions(ctx, options)

	var user *users.User
	err := workflow.ExecuteActivity(ctx, GetUserActivity, userId).Get(ctx, &user)
	if err != nil {
		return "", err
	}

	if user.UserType != int32(users.UserType_UserTypeMember) {
		return "User is not a member, skipping promotion", nil
	}

	var proms []model.RegisterPromotion
	err = workflow.ExecuteActivity(ctx, GetRegisterPromotionActivity, user).Get(ctx, &proms)
	if err != nil {
		return "", err
	}

	var userBankType []string
	err = workflow.ExecuteActivity(ctx, GetUserBankTypeActivity, userId, user.CompanyId).Get(ctx, &userBankType)
	if err != nil {
		return "", err
	}
	tProms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice(proms))
	if len(proms) == 0 {
		return "no promotion fit user bank type, skipping...", nil
	}
	tProms = validPromotionByUserMemberType(getUserMemberType(user), tProms)
	if len(tProms) == 0 {
		return "no promotion fit user member type, skipping...", nil
	}
	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, user.CompanyId).Get(ctx, &companyBasicInfo)
	if err != nil {
		return "", err
	}
	timezone := "UTC"
	orderPrefix := ""
	if companyBasicInfo != nil {
		timezone = companyBasicInfo.Timezone
		orderPrefix = companyBasicInfo.OrderPrefix
	}

	proms = ToConcreteSlice[model.RegisterPromotion](tProms)
	for _, prom := range proms {
		for _, condition := range prom.RegisterPromotionConditionList {
			if !(user.CreateTime >= condition.MemberCreateStart && user.CreateTime < condition.MemberCreateEnd) {
				continue
			}
			for _, currencyInfo := range condition.CurrencyAmountInfoList {
				promAmount := currencyInfo.PromotionStable

				newUniqueKey := idMaker.GenerateOrderIdNumberWithPrefix(orderPrefix, timezone)
				promTrans := &model.PromotionTransaction{
					TransactionId:       fmt.Sprintf("%d[%d][%s]", user.CreateTime, user.Id, currencyInfo.Currency),
					NewUniqueKey:        newUniqueKey,
					PromotionId:         prom.Promotion.Id,
					ConditionId:         condition.Id,
					ConditionCurrencyId: currencyInfo.Id,
					UserId:              user.Id,
					Amount:              promAmount,
					Currency:            currencyInfo.Currency,
					CompanyId:           user.CompanyId,
					Key:                 int32(promotion.PromotionType_PromotionTypeRegister),
					AutoTimeStamp:       model.AutoTimeStamp{CreateTime: user.CreateTime},
				}

				err = workflow.ExecuteActivity(ctx, CreatePromotionTransactionActivity, promTrans).Get(ctx, &promTrans)
				if err != nil {
					return "", err
				}

				grantArgs := grantPromotionBonusArgs{
					PromTransaction:            promTrans,
					CompanyId:                  promTrans.CompanyId,
					UserId:                     user.Id,
					PromotionAmount:            promAmount,
					PromotionRequireAmountFlow: promAmount.Mul(condition.PromotionRequireAmountFlowMultiplier),
					PromotionType:              int32(promotion.PromotionType_PromotionTypeRegister),
					Promotion:                  &prom.Promotion,
					Currency:                   currencyInfo.Currency,
					Timezone:                   timezone,
					OrderPrefix:                orderPrefix,
				}

				var grantResp *cashFlow.GrantPromotionResponse
				err = workflow.ExecuteActivity(ctx, GrantPromotionBonusActivity, grantArgs.ToCashFlowGrantPromotionRequest()).Get(ctx, &grantResp)
				if err != nil {
					return "", err
				}
			}
		}
	}

	return fmt.Sprintf("register promotion for user(%d) success", user.Id), nil
}

// GetRegisterPromotionActivity 获取用户匹配的注册活动
func GetRegisterPromotionActivity(ctx context.Context, user *users.User) ([]model.RegisterPromotion, error) {
	proms, _, err := svcCtx.Dao.RegisterPromotionDao().List(ctx, db.PromotionFilterScope(
		db.EventTimeScope(user.CreateTime),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeRegister)),
		db.PromotionCompanyScope(user.CompanyId),
		db.DisabledScope(false),
	))
	if err != nil {
		return nil, err
	} else if len(proms) == 0 {
		return nil, nil
	}

	return proms, nil
}

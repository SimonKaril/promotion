package workflows

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
	"time"
)

const (
	InvitePromotionWorkflowTaskQueue = "invite-promotion-workflow"
)

func InvitePromotionWorkflow(ctx workflow.Context, userId int64) (string, error) {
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

	var inviteResp *users.GetUserInvitationDetailResponse
	err := workflow.ExecuteActivity(ctx, GetUserInvitationDetailActivity, userId).Get(ctx, &inviteResp)
	if err != nil {
		return "", err
	}

	// 该活动只开放给会员
	if inviteResp.UserInfo.UserType != int32(users.UserType_UserTypeMember) {
		return "User is not a member, skipping promotion", nil
	}

	// 没有邀请人不参加活动
	if inviteResp.InvitationInfo.InviterId == 0 {
		return "User has no inviter, skipping promotion", nil
	}

	var inviter *users.User
	err = workflow.ExecuteActivity(ctx, GetUserActivity, inviteResp.InvitationInfo.InviterId).Get(ctx, &inviter)
	if err != nil {
		return "", err
	}

	// 活动只开放给会员邀请会员
	if inviter.UserType != int32(users.UserType_UserTypeMember) {
		return "Inviter is not a member, skipping promotion", nil
	}

	var proms []model.InvitePromotion
	err = workflow.ExecuteActivity(ctx, ListInvitePromotionActivity, inviteResp.UserInfo.CompanyId, inviteResp.UserInfo.CreateTime).Get(ctx, &proms)
	if err != nil {
		return "", err
	}

	if len(proms) == 0 {
		return "No promotion available", nil
	}

	// 过滤邀请人用户类型符合的活动
	var inviterUserType int32
	if inviter.AgentId == inviter.CompanyId {
		inviterUserType = promEnum.DirectMember
	} else {
		inviterUserType = promEnum.AgentMember
	}

	isUserTypeApplicable := false
	for _, prom := range proms {
		if utils.SliceHas(prom.InvitePromotionCustom.ApplicableUserTypes, inviterUserType) {
			isUserTypeApplicable = true
			break
		}
	}
	if !isUserTypeApplicable {
		return "No promotion available for inviter user type", nil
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
	err = workflow.ExecuteActivity(ctx, CreateUserInvitationStatActivity, stats).Get(ctx, nil)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("invite promotion for user(%d), success", userId), nil
}

func CreateUserInvitationStatActivity(ctx context.Context, stats *model.UserInvitationStat) error {
	_, err := svcCtx.Dao.UserInvitationStatsDao().Create(ctx, stats)
	if err != nil {
		if !utils.IsDuplicateKeyError(err) {
			return err
		}
	}
	return nil
}

func ListInvitePromotionActivity(ctx context.Context, companyId, userCreateTime int64) ([]model.InvitePromotion, error) {
	scopes := []db.Scopef{
		db.PromotionCompanyScope(companyId),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
		db.EventTimeScope(userCreateTime),
		db.DisabledScope(false),
	}
	promotionScope := db.PromotionFilterScope(scopes...)
	proms, _, err := svcCtx.Dao.UserInvitePromotionDao().List(ctx, promotionScope)
	return proms, err
}

func GetUserInvitationDetailActivity(ctx context.Context, userId int64) (*users.GetUserInvitationDetailResponse, error) {
	inviteResp, err := users.NewUsersClient(svcCtx.UsersCli.Conn()).GetUserInvitationDetail(ctx, &users.GetUserInvitationDetailRequest{UserId: userId})
	if err != nil {
		return nil, err
	}
	if inviteResp.BaseResp.Code != svcErr.Success {
		return nil, errors.Errorf("GetUserInvitationDetail err(%+v)", inviteResp.BaseResp)
	}
	return inviteResp, nil
}

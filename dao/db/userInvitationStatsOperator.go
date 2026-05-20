package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserInvitationStatsOperator struct {
	mixin.SessionMixin
}

func (o *UserInvitationStatsOperator) Get(ctx context.Context, stat *model.UserInvitationStat) (*model.UserInvitationStat, error) {
	return stat, o.GetSessionContext(ctx).Where(stat).First(stat).Error
}

func (o *UserInvitationStatsOperator) Create(ctx context.Context, stats *model.UserInvitationStat) (*model.UserInvitationStat, error) {
	return stats, o.GetSessionContext(ctx).Create(stats).Error
}

func (o *UserInvitationStatsOperator) List(ctx context.Context, scope ...Scopef) ([]model.UserInvitationStat, int64, error) {
	var stats []model.UserInvitationStat
	var total int64
	return stats, total, o.GetSessionContext(ctx).Scopes(scope...).Find(&stats).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (o *UserInvitationStatsOperator) PageList(ctx context.Context, scope ...Scopef) ([]model.UserInvitationStat, error) {
	var stats []model.UserInvitationStat
	return stats, o.GetSessionContext(ctx).Scopes(scope...).Find(&stats).Error
}

func (o *UserInvitationStatsOperator) Count(ctx context.Context, scope ...Scopef) (int64, error) {
	var total int64
	return total, o.GetSessionContext(ctx).Scopes(scope...).Count(&total).Error
}

func (o *UserInvitationStatsOperator) InviterIdListGroupInviterOrderTime(ctx context.Context, scope ...Scopef) ([]int64, error) {
	var inviterIds []int64
	return inviterIds, o.GetSessionContext(ctx).Model(model.UserInvitationStat{}).Select("inviter_id").Scopes(scope...).Group("inviter_id").Order("MAX(invitee_register_time) DESC").Find(&inviterIds).Error
}

type InviterInviteCounts map[int64]int64

func (o *UserInvitationStatsOperator) CountGroupByInviter(ctx context.Context, scope ...Scopef) (InviterInviteCounts, error) {
	results := make(InviterInviteCounts)
	rows, err := o.GetSessionContext(ctx).Model(model.UserInvitationStat{}).Scopes(scope...).
		Select("inviter_id, COUNT(*) as count").Group("inviter_id").Offset(-1).Limit(-1).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var inviterId int64
		var count int64
		err = rows.Scan(&inviterId, &count)
		if err != nil {
			return nil, err
		}
		results[inviterId] = count
	}

	return results, nil

}

func (o *UserInvitationStatsOperator) Update(ctx context.Context, update *model.UserInvitationStat) error {
	return o.GetSessionContext(ctx).Updates(update).Error
}

// BatchUpdateInviteeDisbursed 在一次 UPDATE 里把多行 user_invitation_stat 的 invitee_disbursed 翻成 true。
// 用于 invite scheduler 的批量被邀请人发奖：相比 Update(struct) 单行循环，只走一次 SQL。
// 注意：和 Update(struct{InviteeDisbursed:true}) 等价 —— 因为非零值才会被写，
// 这里直接 Update("invitee_disbursed", true) 绕开 zero-value 跳过逻辑，也避免歧义。
func (o *UserInvitationStatsOperator) BatchUpdateInviteeDisbursed(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return o.GetSessionContext(ctx).
		Model(&model.UserInvitationStat{}).
		Where("id IN ?", ids).
		Update("invitee_disbursed", true).Error
}

// BatchUpdateDisbursed 同 BatchUpdateInviteeDisbursed，用于邀请人侧的 disbursed 翻位。
func (o *UserInvitationStatsOperator) BatchUpdateDisbursed(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return o.GetSessionContext(ctx).
		Model(&model.UserInvitationStat{}).
		Where("id IN ?", ids).
		Update("disbursed", true).Error
}

// RevertDisbursed 把指定 (inviteeId, inviterId) 的 user_invitation_stat 中的发放标志位复位为 false
// 用于 invite 邀请送的 saga 补偿：当 disbursement workflow 的 GrantPromotion 终态失败后，
// 把 scheduler 之前置上的 Disbursed / InviteeDisbursed 标志还原，下次 scheduler 才能再次重试发奖
// 必须用 Update + 显式列名而不是 Updates(struct)，因为 gorm 的 Updates(struct) 会忽略 zero-value
// (false 是 bool 的 zero-value，会被直接跳过)
func (o *UserInvitationStatsOperator) RevertDisbursed(ctx context.Context, inviteeId, inviterId int64, isInvitee bool) error {
	column := "disbursed"
	if isInvitee {
		column = "invitee_disbursed"
	}
	return o.GetSessionContext(ctx).
		Model(&model.UserInvitationStat{}).
		Where("invitee_id = ? AND inviter_id = ?", inviteeId, inviterId).
		Update(column, false).Error
}

func (o *UserInvitationStatsOperator) OldUpdate(ctx context.Context, update *model.UserInvitationStat) error {
	return o.GetSessionContext(ctx).Updates(update).Error
}

func (o *UserInvitationStatsOperator) DistinctIntRow(ctx context.Context, name string, scope ...Scopef) ([]int64, error) {
	var distinct []int64
	return distinct, o.GetSessionContext(ctx).Distinct(name).Scopes(scope...).Find(&distinct).Error
}

func newUserInvitationStatsOpr(conn gorm.DB) *UserInvitationStatsOperator {
	opr := &UserInvitationStatsOperator{}
	opr.SetTable(model.TableNameUserInvitationStat)
	opr.SetConnection(conn)
	return opr
}

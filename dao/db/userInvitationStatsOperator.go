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

func (o *UserInvitationStatsOperator) PageList(ctx context.Context, scope ...Scopef) ([]model.UserInvitationStat, int64, error) {
	var stats []model.UserInvitationStat
	var total int64
	return stats, total, o.GetSessionContext(ctx).Scopes(scope...).Find(&stats).Count(&total).Error
}

func (o *UserInvitationStatsOperator) InviterIdListGroupInviterOrderTime(ctx context.Context, scope ...Scopef) ([]int64, int64, error) {
	var inviterIds []int64
	var total int64
	return inviterIds, total, o.GetSessionContext(ctx).Model(model.UserInvitationStat{}).Select("inviter_id").Scopes(scope...).Group("inviter_id").Order("MAX(invitee_register_time) DESC").Find(&inviterIds).Count(&total).Error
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

func (o *UserInvitationStatsOperator) OldUpdate(ctx context.Context, update *model.UserInvitationStat) error {
	return o.GetSessionContext(ctx).Updates(update).Error
}

func newUserInvitationStatsOpr(conn gorm.DB) *UserInvitationStatsOperator {
	opr := &UserInvitationStatsOperator{}
	opr.SetTable(model.TableNameUserInvitationStat)
	opr.SetConnection(conn)
	return opr
}

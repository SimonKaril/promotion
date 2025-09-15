package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserSpinTimesRecordOperator struct {
	mixin.SessionMixin
}

func newUserSpinTimesRecordOpr(conn gorm.DB) *UserSpinTimesRecordOperator {
	opr := &UserSpinTimesRecordOperator{}
	opr.SetTable(model.TableNameUserSpinTimesRecord)
	opr.SetConnection(conn)
	return opr
}

func (u *UserSpinTimesRecordOperator) GetByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (*model.UserSpinTimesRecord, error) {
	var m model.UserSpinTimesRecord
	return &m, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Find(&m).Error
}

func (u *UserSpinTimesRecordOperator) Save(ctx context.Context, m ...*model.UserSpinTimesRecord) error {
	return u.GetSessionContext(ctx).Save(m).Error
}

func (u *UserSpinTimesRecordOperator) Create(ctx context.Context, m ...*model.UserSpinTimesRecord) error {
	return u.GetSessionContext(ctx).Create(m).Error
}

func (u *UserSpinTimesRecordOperator) GetNearestRecordByUserIds(ctx context.Context, userIds []int64, promotionId int64) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0, len(userIds))

	subQuery := u.GetSessionContext(ctx).
		Select("user_id AS uid, MAX(id) AS latest_id").
		Where("user_id IN (?)", userIds).
		Where("promotion_id = ?", promotionId).
		Group("uid").
		Group("currency")

	return list, u.GetSessionContext(ctx).
		Joins("JOIN (?) AS latest ON user_spin_times_record.user_id = latest.uid AND user_spin_times_record.id = latest.latest_id", subQuery).
		Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) PageListUserIds(ctx context.Context, promotionId int64, pageSize, offset int) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0, pageSize)

	subQuery := u.GetSessionContext(ctx).
		Model(&model.UserSpinTimesRecord{}).
		Select("user_id AS uid, MAX(id) AS latest_id, currency").
		Where("residue_times > 0").
		Where("promotion_id = ?", promotionId).
		Group("user_id").
		Group("currency")

	query := u.GetSessionContext(ctx).
		Model(&model.UserSpinTimesRecord{}).
		Joins("JOIN (?) AS latest ON user_spin_times_record.user_id = latest.uid AND user_spin_times_record.id = latest.latest_id", subQuery).
		Limit(pageSize).
		Offset(offset)

	return list, query.Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) PageListByDate(ctx context.Context, scopes ...Scopef) (int64, []*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0)
	var total int64
	return total, list, u.GetSessionContext(ctx).
		Select("MAX(id) as id",
			"create_date",
			"MAX(user_id) as user_id",
			"MAX(promotion_id) as promotion_id",
			"ANY_VALUE(currency) AS currency",
			"SUM(last_day_residue_times) as last_day_residue_times",
			"SUM(system_gift_times) as system_gift_times",
			"SUM(manual_gift_times) as manual_gift_times",
			"SUM(used_times) as used_times",
			"SUM(residue_times) as residue_times",
			"MAX(create_time) as create_time",
		).Scopes(scopes...).Find(&list).Limit(-1).Offset(-1).Count(&total).Error
}

func (u *UserSpinTimesRecordOperator) CountByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error) {
	var count int64

	if where != nil {
		return count, u.GetSessionContext(ctx).
			Model(&model.UserSpinTimesRecord{}).
			Select("user_id AS uid, MAX(id) AS latest_id, currency").
			Where(where).
			Scopes(scopes...).
			Count(&count).Error
	} else {
		return count, u.GetSessionContext(ctx).
			Model(&model.UserSpinTimesRecord{}).
			Select("user_id AS uid, MAX(id) AS latest_id, currency").
			Scopes(scopes...).
			Count(&count).Error
	}
}

func (u *UserSpinTimesRecordOperator) SumUsedTimesByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error) {
	var total int64
	db := u.GetSessionContext(ctx).Scopes(scopes...).Select("COALESCE(sum(used_times), 0) as total")
	if where != nil {
		db = db.Where(where)
	}
	return total, db.Scan(&total).Error
}

func (u *UserSpinTimesRecordOperator) ListByUserIds(ctx context.Context, userIds []int64, promotionId int64, scopes ...Scopef) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0)
	return list, u.GetSessionContext(ctx).Where("user_id IN (?)", userIds).Where("promotion_id = ?", promotionId).Scopes(scopes...).Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) ClearUserLotteryTimes(ctx context.Context, promotionId int64) error {
	return u.GetSessionContext(ctx).Model(&model.UserSpinTimesRecord{}).Where("promotion_id = ?", promotionId).Update("residue_times", 0).Error
}

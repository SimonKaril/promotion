package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserMetaDataOperator struct {
	mixin.SessionMixin
}

func (u *UserMetaDataOperator) GetLatestByKey(ctx context.Context, key string) (*model.UserMetaData, error) {
	data := &model.UserMetaData{}
	return data, u.GetSessionContext(ctx).Where("`key` = ?", key).Order("id DESC").Limit(1).Find(&data).Error
}

func (u *UserMetaDataOperator) ListByKeys(ctx context.Context, keys []string) ([]*model.UserMetaData, error) {
	data := make([]*model.UserMetaData, len(keys))
	return data, u.GetSessionContext(ctx).Where("`key` IN ?", keys).Find(&data).Error
}

func (u *UserMetaDataOperator) Save(ctx context.Context, data *model.UserMetaData) error {
	return u.GetSessionContext(ctx).Create(data).Error
}

func newUserMetaDataOpr(conn gorm.DB) *UserMetaDataOperator {
	opr := &UserMetaDataOperator{}
	opr.SetTable(model.TableNameUserMetaData)
	opr.SetConnection(conn)
	return opr
}

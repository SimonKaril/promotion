package scheduledTask

import (
	"context"
	"flag"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/zeromicro/go-zero/core/conf"
	"gorm.io/datatypes"
	"testing"
)

func TestInsertPromotionTransaction(t *testing.T) {
	flag.Parse()
	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	m := &model.PromotionTransaction{
		Id:                  1111,
		TransactionId:       "121",
		PromotionId:         1,
		ConditionId:         2,
		UniqueKey:           "111",
		ConditionCurrencyId: 0,
		UserId:              0,
		Currency:            "",
		Key:                 0,
		Source:              0,
		CompanyId:           0,
		Extra:               datatypes.JSONType[model.PromotionTransactionExtra]{},
		NewUniqueKey:        "",
		AutoTimeStamp:       model.AutoTimeStamp{},
	}

	err := svcCtx.Dao.PromotionTransactionDao().Create(context.Background(), m)
	if err != nil {
		t.Error(err)
		return
	}
}

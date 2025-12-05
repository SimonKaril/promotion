package scheduledTask

import (
	"context"
	"flag"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
	"testing"
	"time"
)

//测试condition 97 2天 98 4天
//总充值     总流水       单笔最大            活动奖励
//97 CNY,0.000000,2000.000000,100.000000,202.000000
//97 USDT,1000.000000,2000.000000,0.000000,200.000000
//98 USDT,0.000000,2001.000000,101.000000,204.000000
//98 CNY,1001.000000,2001.000000,0.000000,200.000000

func TestSignTaskJob(t *testing.T) {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
		TraceID: instrument.RandString(32),
		SpanID:  instrument.RandString(16),
	})
	logx.WithContext(ctx).Infof("signInPromotionTask run at %v", time.Now().String())
	// 清除数据
	err := svcCtx.Dao.TransactionDao().Execute(ctx, "truncate table user_sign_in_reward")
	if err != nil {
		t.Fatal(err)
	}
	// 清除数据
	err = svcCtx.Dao.TransactionDao().Execute(ctx, "truncate table user_sign_in_record")
	if err != nil {
		t.Fatal(err)
	}

	//生成测试记录
	if _, err := insertTestSQL(ctx, svcCtx); err != nil {
		t.Fatal(err)
	}
	records, err := svcCtx.Dao.SignInRecordDao().GetNotGenerateData(ctx)
	if err != nil {
		logx.WithContext(ctx).Infof("signInPromotionTask GetNotGenerateData error: %v", err)
		return
	}
	logic.NewSignInCronJob(svcCtx).Execute(ctx, records, true)

	err = checkRecords(records, t)
	if err != nil {
		t.Fatal(err)
	}
}

func insertTestSQL(ctx context.Context, svcCtx *svc.ServiceContext) ([]*model.UserSignInRecord, error) {
	rec1 := model.UserSignInRecord{ //未完成
		UserID:      1,
		CompanyID:   1,
		PromotionID: 10,
		SignDays:    1,
		Extra:       datatypes.NewJSONType(model.UserSignInRecordExtra{CurrencyConditionIds: []int64{101}}),
		AutoTimeStamp: model.AutoTimeStamp{
			CreateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
			UpdateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
		},
	}
	//97 两天 1000 2000 100
	rec2 := model.UserSignInRecord{ //97 cond 双币完成
		UserID:      2,
		CompanyID:   1,
		PromotionID: 10,
		SignDays:    4,
		Extra:       datatypes.NewJSONType(model.UserSignInRecordExtra{CurrencyConditionIds: []int64{101}}),
		AutoTimeStamp: model.AutoTimeStamp{
			CreateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
			UpdateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
		},
	}

	rec3 := model.UserSignInRecord{ //97 98 cond都完成
		UserID:      3,
		CompanyID:   1,
		PromotionID: 10,
		SignDays:    4,
		Extra:       datatypes.NewJSONType(model.UserSignInRecordExtra{}),
		AutoTimeStamp: model.AutoTimeStamp{
			CreateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
			UpdateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
		},
	}

	rec4 := model.UserSignInRecord{ //97 cond 完成CNY
		UserID:      4,
		CompanyID:   1,
		PromotionID: 10,
		SignDays:    4,
		Extra:       datatypes.NewJSONType(model.UserSignInRecordExtra{}),
		AutoTimeStamp: model.AutoTimeStamp{
			CreateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
			UpdateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
		},
	}

	rec5 := model.UserSignInRecord{ //98 cond 完成USDT
		UserID:      5,
		CompanyID:   1,
		PromotionID: 10,
		SignDays:    4,
		Extra:       datatypes.NewJSONType(model.UserSignInRecordExtra{}),
		AutoTimeStamp: model.AutoTimeStamp{
			CreateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
			UpdateTime: time.Now().AddDate(0, 0, -4).UnixMilli(),
		},
	}
	records := []*model.UserSignInRecord{&rec1, &rec2, &rec3, &rec4, &rec5}
	err := svcCtx.Dao.SignInRecordDao().BatchSave(ctx, records)
	return records, err
}

func checkRecords(records []*model.UserSignInRecord, t *testing.T) error {
	rec1, rec2, rec3, rec4, rec5 := records[0], records[1], records[2], records[3], records[4]
	t.Logf("1 checkRecords %v", rec1)
	if rec1.AwardGenerated != promEnum.SignInAwardProcessed {
		t.Errorf("award:%d generated not processed", rec1.UserID)
	}
	if rec1.Extra.Data().CurrencyConditionIds[0] != 101 || len(rec1.Extra.Data().CurrencyConditionIds) != 1 {
		t.Errorf("award:%d %v extra process error", rec1.UserID, rec1.Extra.Data())
	}
	t.Logf("2 checkRecords %v", rec2)
	if rec2.AwardGenerated != promEnum.SignInAwardGenerated {
		t.Errorf("award:%d generated not generated", rec2.UserID)
	}
	if len(rec2.Extra.Data().CurrencyConditionIds) != 2 {
		t.Errorf("award:%d %v extra process error", rec2.UserID, rec2.Extra.Data())
	}
	t.Logf("3 checkRecords %v", rec3)
	if rec3.AwardGenerated != promEnum.SignInAwardGenerated {
		t.Errorf("award:%d generated not generated", rec3.UserID)
	}
	if len(rec3.Extra.Data().CurrencyConditionIds) != 2 {
		t.Errorf("award:%d %v extra process error", rec3.UserID, rec3.Extra.Data())
	}
	t.Logf("4 checkRecords %v", rec4)
	if rec4.AwardGenerated != promEnum.SignInAwardGenerated {
		t.Errorf("award:%d generated not processed", rec4.UserID)
	}
	if len(rec4.Extra.Data().CurrencyConditionIds) != 1 || rec4.Extra.Data().CurrencyConditionIds[0] != 101 {
		t.Errorf("award:%d %v extra process error", rec4.UserID, rec4.Extra.Data())
	}
	t.Logf("5 checkRecords %v", rec5)
	if rec5.AwardGenerated != promEnum.SignInAwardGenerated {
		t.Errorf("award:%d generated not processed", rec5.UserID)
	}
	if len(rec5.Extra.Data().CurrencyConditionIds) != 1 {
		t.Errorf("award:%d %v extra process error", rec5.UserID, rec5.Extra.Data())
	}
	return nil
}

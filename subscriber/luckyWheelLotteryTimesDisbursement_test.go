package subscriber

import (
	"context"
	"flag"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"testing"
	"time"
)

var configFile = flag.String("f", "../etc/local.yaml", "the config file")

const (
	withdrawRequireAmountFlow = 500
	depositTotalAmount        = 1000
	promotionTotalAmountFlow  = 1500
)

func Test_LuckyWheelProcess(t *testing.T) {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx := svc.NewServiceContext(c)

	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	h := NewMQSubHandler(svcCtx)
	err := h.testProcessLuckyWheelPromotion(ctx, "CNY", 1, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("processLuckyWheelPromotion err: %v", err)
		return
	}
}

func (p *MQSubHandler) testProcessLuckyWheelPromotion(ctx context.Context, currency string, userId, createTime int64) error {
	userResp := &users.GetUserInfoByUserIdResponse{
		User: &users.User{
			Id:         userId,
			CompanyId:  1,
			UserType:   0,
			CreateTime: 1743045383902,
		},
	}

	if userResp.User.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	prom, err := p.getAvailableLuckyWheelPromotion(ctx, userResp.User.CompanyId, createTime)
	if err != nil {
		logx.WithContext(ctx).Errorf("getAvailableLuckyWheelPromotion err: %v", err)
		return err
	}
	if prom == nil {
		return nil
	}
	join, _ := p.validateUserJoinPromotionStartTime(ctx, userResp.User, &prom.Promotion)
	if !join {
		logx.WithContext(ctx).Infof("user:%d is not suitable for prom:%v", userId, prom)
		return nil
	}
	//到这里的用户都是参与状态的
	//获取用户的流水
	userAmountFlow := &model.UserAmountFlow{
		Id:                 1,
		UserId:             userId,
		PromotionId:        1,
		Currency:           currency,
		WithdrawAmountFlow: decimal.NewFromInt(withdrawRequireAmountFlow),
	}
	withdrawRequireAmountFlow := decimal.Zero
	totalAmountFlow := decimal.NewFromInt(promotionTotalAmountFlow)
	if withdrawRequireAmountFlow.GreaterThan(decimal.Zero) {
		logx.WithContext(ctx).Infof("user:%d withdraw require amount flow is not reached: %d", userId, withdrawRequireAmountFlow.IntPart())
		return nil
	}
	//获取用户累计充值
	depositAmount := decimal.NewFromInt(depositTotalAmount)

	condCurrencies, err := p.getMeetLuckyWheelCondCurrencies(ctx, depositAmount, totalAmountFlow, userAmountFlow, prom)
	if err != nil {
		return err
	}
	err = p.updateUserSpinTimesRecord(ctx, prom.PromotionId, userId, condCurrencies, "Asia/Shanghai")
	if err != nil {
		return err
	}

	return nil
}

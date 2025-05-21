package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"go.temporal.io/sdk/client"
)

type BetDetail struct {
	Id              int64           `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	BetStatus       int32           `gorm:"column:bet_status;not null;default:0;comment:注单状态与APISYS状态一致 0注单提交 1:下单成功(createBet) 2:注单结算(settlement) 5:重新结算(resettlement) 6:投注被取消(cancelBet) 7:投注失败(betFailed)" json:"bet_status"` // 注单状态 0注单提交 1下单成功 2下单失败
	GameId          int32           `gorm:"column:game_id;not null;comment:游戏id" json:"game_id"`                                                                                                                                 // 游戏id
	GameKey         string          `gorm:"column:game_key;not null;comment:游戏key" json:"game_key"`                                                                                                                              // 游戏key
	OrderNo         string          `gorm:"column:order_no;not null;comment:订单号" json:"order_no"`                                                                                                                                // 订单号
	Account         string          `gorm:"column:account;not null;comment:用户账号" json:"account"`                                                                                                                                 // 用户账号
	UserId          int64           `gorm:"column:user_id;not null;comment:用户id" json:"user_id"`                                                                                                                                 // 用户id
	BetId           int64           `gorm:"column:bet_id;not null;comment:投注id" json:"bet_id"`                                                                                                                                   // 投注id
	Currency        string          `gorm:"column:currency;not null;comment:币种" json:"currency"`                                                                                                                                 // 币种key
	Amount          decimal.Decimal `gorm:"column:amount;not null;comment:下注金额" json:"amount"`                                                                                                                                   // 下注金额
	EffectiveAmount decimal.Decimal `gorm:"column:effective_amount;not null;comment:有效投注 结算后如果 type 是 和 结算流水是0, 中或不中是 betAmount" json:"effective_amount"`                                                                        // 有效投注 结算后如果 type 是 和 结算流水是0, 中或不中是 betAmount
	CreateTime      int64           `gorm:"column:create_time;comment:创建时间" json:"create_time"`                                                                                                                                  // 创建时间
	UpdateTime      int64           `gorm:"column:update_time;comment:修改时间" json:"update_time"`                                                                                                                                  // 修改时间
	SettlementTime  int64           `gorm:"column:settlement_time;not null;default:0;comment:结算时间" json:"settlement_time"`                                                                                                       // 结算时间
}

func (p *MQSubHandler) BetSettlementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})
	var receiveData mqMsg.GamesBetDetailUpdateSyncDoris
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("Promotion BetSettlementHandler json parse err(%+v), message: %s", err, string(event.Message().Body))
		return nil
	}

	var betDetail BetDetail
	if err = json.Unmarshal(receiveData.Model, &betDetail); err != nil {
		logx.WithContext(ctx).Errorf("Promotion BetSettlementHandler json parse err(%+v), message: %s", err, string(receiveData.Model))
	}
	logx.WithContext(ctx).Infof("Promotion BetSettlementHandler receives bet userId:%d betId:%d status:%d detail:%+v", receiveData.UserId, receiveData.BetId, receiveData.Status, betDetail)

	//err = p.processLuckyWheelPromotion(ctx, betDetail.Currency, betDetail.UserId, betDetail.SettlementTime)
	//if err != nil {
	//	logx.WithContext(ctx).Errorf("Promotion BetSettlementHandler processLuckyWheelPromotion err:%+v", err)
	//	return err
	//}

	_, err = p.svcCtx.TemporalCli.ExecuteWorkflow(ctx,
		client.StartWorkflowOptions{
			TaskQueue: workflows.LuckyWheelPromotionWorkflowTaskQueue,
			ID:        workflows.GetLuckyWheelPromotionWorkflowId(betDetail.UserId, betDetail.SettlementTime, betDetail.Currency),
		},
		workflows.LuckyWheelPromotionWorkflow,
		betDetail.Currency,
		betDetail.UserId,
		betDetail.SettlementTime,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("Unable to start LuckyWheelPromotionWorkflow err(%+v)", err)
		return
	}

	return nil
}

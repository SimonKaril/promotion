package subscriber

import (
	"fmt"
	"strconv"
	"time"

	"git.168tzi.com/cash/common/mq/kafka"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"github.com/zeromicro/go-zero/core/collection"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	TopicDepositOrderPromotions     = "cash.topic.promotion.deposit-order"
	TopicDepositOrderPromotionsDied = "cash.topic.promotion.deposit-order.died"
	TopicRegisterPromotion          = "cash.topic.promotion.register"
	TopicRegisterPromotionDied      = "cash.topic.promotion.register.died"
	TopicInvitePromotion            = "cash.topic.promotion.invite"
	TopicInvitePromotionDied        = "cash.topic.promotion.invite.died"
	// 为了解决循环引用问题，将该topic放到mq中
	//TopicLuckyWheelDisbursement             = "cash.topic.promotion.lucky-wheel-disbursement"
	//TopicLuckyWheelDisbursementDied         = "cash.topic.promotion.lucky-wheel-disbursement.died"
	TopicInviteDisbursement               = "cash.topic.promotion.invite-disbursement"
	TopicInviteDisbursementDied           = "cash.topic.promotion.invite-disbursement.died"
	TopicWalletAmountFlowUpdateNotify     = "cash.topic.finance.wallet-amount-flow-update.notify"
	TopicWalletAmountFlowUpdateNotifyDied = "cash.topic.finance.wallet-amount-flow-update.notify.died"
)

type MQSubHandler struct {
	svcCtx              *svc.ServiceContext
	bk                  broker.Broker
	activeInvitePromoCh activeInvitePromotionsCache
	inviteeStatsCh      *collection.Cache
}

func (p *MQSubHandler) GetSvcCtx() *svc.ServiceContext {
	return p.svcCtx
}

func NewMQSubHandler(svcCtx *svc.ServiceContext) *MQSubHandler {
	// kafka 初始化
	bk, err := kafka.NewKafkaBroker(svcCtx.Config.Kafka.Address, kafka.PttRandom, kafka.CnmNewest)
	if err != nil {
		logx.Errorf("init kafka broker err (%v)", err)
		panic(0)
	}
	inviteeStatsCh, err := collection.NewCache(
		inviteeStatsCacheTTL,
		collection.WithLimit(inviteeStatsCacheLimit),
		collection.WithName("invitee-stats"),
	)
	if err != nil {
		logx.Errorf("init invitee stats cache err (%v)", err)
		panic(0)
	}
	return &MQSubHandler{
		svcCtx:         svcCtx,
		bk:             bk,
		inviteeStatsCh: inviteeStatsCh,
	}
}

func (p *MQSubHandler) Subscriber() {
	if _, err := p.bk.Subscribe(mqMsg.TopicCashFlowDepositOrder, p.DepositOrderPromotionsHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.deposit-order-promotions.sync"
	}); err != nil {
		logx.Errorf("cashFlow deposit order sync for deposit-promotion subscriber err(%v)", err)
		panic(0)
	}
	if _, err := p.bk.Subscribe(TopicDepositOrderPromotions, p.DepositOrderPromotionsHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.deposit-order-promotions.sync"
	}); err != nil {
		logx.Errorf("cashFlow deposit order sync for deposit-promotion subscriber err(%v)", err)
		panic(0)
	}
	if _, err := p.bk.Subscribe(mqMsg.TopicUsersRegister, p.RegisterPromotionHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.register-promotion.sync"
	}); err != nil {
		logx.Errorf("users register sync for first-deposit-promotion subscriber err(%v)", err)
		panic(0)
	}
	if _, err := p.bk.Subscribe(TopicRegisterPromotion, p.RegisterPromotionHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.register-promotion.sync"
	}); err != nil {
		logx.Errorf("users register sync for first-deposit-promotion subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(mqMsg.TopicUsersRegister, p.InvitePromotionHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.invite-promotion-register.sync"
	}); err != nil {
		logx.Errorf("users register sync for invite-promotion subscriber err(%v)", err)
		panic(0)
	}
	if _, err := p.bk.Subscribe(TopicInvitePromotion, p.InvitePromotionHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.invite-promotion-register.sync"
	}); err != nil {
		logx.Errorf("users register sync for invite-promotion subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(mq.TopicLuckyWheelDisbursement, p.LuckyWheelDisbursementHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.lucky-wheel-promotion-disbursement.sync"
	}); err != nil {
		logx.Errorf("lucky wheel disbursement sync subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(TopicInviteDisbursement, p.InvitePromotionDisbursementHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.invite-promotion-disbursement.sync"
	}); err != nil {
		logx.Errorf("invite promotion disbursement sync subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(TopicWalletAmountFlowUpdateNotify, p.WalletAmountFlowUpdateHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.lucky-wheel-promotion-bet.sync"
	}); err != nil {
		logx.Errorf("lucky wheelo promotion bet sync subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(mqMsg.TopicFinanceNotifyBalanceChange, p.BalanceChangeHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.lucky-wheel-promotion-deposit.sync"
	}); err != nil {
		logx.Errorf("lucky wheel promotion deposit sync subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(mq.TopicSignInDisbursement, p.SignInDisbursementHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.sign-in-promotion-disbursement.sync"
	}); err != nil {
		logx.Errorf("sign in disbursement subscriber err(%v)", err)
		panic(0)
	}

	if _, err := p.bk.Subscribe(mqMsg.TopicBulkRewardsDisbursement, p.BulkRewardsDisbursementHandler, func(opt *broker.SubscribeOptions) {
		opt.AutoAck = false
		opt.Queue = "group.id.promotion.bulk-rewards-disbursement.sync"
	}); err != nil {
		logx.Errorf("TopicBulkRewardsDisbursement  disbursement subscriber err(%v)", err)
		panic(0)
	}
}

func (p *MQSubHandler) retry(retryTopic, diedTopic string, event broker.Event, subscriberErr error) {
	logx.Infof("retry function retryTopic(%s) diedTopic(%s) event(%+v) subscriberErr(%+v)", retryTopic, diedTopic, event, subscriberErr)
	header := event.Message().Header
	if header == nil {
		header = make(map[string]string)
	}
	retry, ok := header["retry"]
	if !ok {
		retry = "0"
	}
	retryTimes, _ := strconv.ParseInt(retry, 10, 64)
	header[fmt.Sprintf("%d-error", retryTimes)] = fmt.Sprintf("%+v", subscriberErr)

	var target string

	if retryTimes < 10 {
		retryTimes += 1
		header["retry"] = strconv.FormatInt(retryTimes, 10)
		target = retryTopic
		time.Sleep(10 * time.Second * time.Duration(retryTimes))
	} else {
		target = diedTopic
	}
	err := p.bk.Publish(target, &broker.Message{Body: event.Message().Body, Header: header})
	if err != nil {
		logx.Errorf("retry function publish msg err(%+v)", err)
	}
	logx.Infof("retry function publish msg success")
}

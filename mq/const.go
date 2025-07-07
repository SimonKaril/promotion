package mq

const (
	TopicLuckyWheelDisbursement     = "cash.topic.promotion.lucky-wheel-disbursement"
	TopicLuckyWheelDisbursementDied = "cash.topic.promotion.lucky-wheel-disbursement.died"
)

type PromotionDisbursementSync struct {
	TransactionId string `json:"transactionId"`
	UserId        int64  `json:"userId"`
}

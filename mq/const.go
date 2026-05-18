package mq

import "git.168tzi.com/cash/promotion/dao/model"

const (
	TopicLuckyWheelDisbursement     = "cash.topic.promotion.lucky-wheel-disbursement"
	TopicLuckyWheelDisbursementDied = "cash.topic.promotion.lucky-wheel-disbursement.died"
)

type PromotionDisbursementSync struct {
	TransactionId string `json:"transactionId"`
	UserId        int64  `json:"userId"`
}

const (
	TopicSignInDisbursement     = "cash.topic.promotion.sign-in-disbursement"
	TopicSignInDisbursementDied = "cash.topic.promotion.sign-in-disbursement.died"
)

type SignInDisbursementSync struct {
	Reward *model.UserSignInReward `json:"reward"`
}

const (
	TopicBulkRewardsDisbursement     = "cash.topic.promotion.bulk-rewards-entrance"
	TopicBulkRewardsDisbursementDied = "cash.topic.promotion.bulk-rewards-entrance.died"
)

type BulkRewardsDisbursementSync struct {
	UserId    int64 `json:"userId"`
	CompanyId int64 `json:"companyId"`
}

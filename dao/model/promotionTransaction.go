package model

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"git.168tzi.com/cash/common/idMaker"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	TableNamePromotionTransaction = "promotion_transaction"
)

type PromotionTransactionExtra struct {
	PromotionSnapshot             *Promotion //promotion信息快照
	DepositPromotionSnapshot      *DepositPromotion
	FirstDepositPromotionSnapshot *FirstDepositPromotion
	RegisterPromotionSnapshot     *RegisterPromotion
	InvitePromotionSnapshot       *InvitePromotion
	LuckyWheelPromotionSnapshot   *LuckyWheelPromotion
	NewUniqueKey                  string // 新版本的唯一标识是统一公司规则的订单号
	EBulkRewardsConfigSnapshot    *EBulkRewardsConfig
	EBulkRewardsAwardConfigNumber *EBulkRewardsAwardConfigNumber
}

type PromotionTransaction struct {
	Id int64 `gorm:"primary_key"`
	// TransactionId + PromotionId + ConditionId 共同构成uniqueKey，保证某活动的某个条件只会引起某订单一次优惠发放
	TransactionId       string          `gorm:"<-:create"` // 与订单uniqueOrderId对应，表示该笔订单触发了优惠
	PromotionId         int64           `gorm:"<-:create"`
	ConditionId         int64           `gorm:"<-:create"` // 不同的优惠条件共用的ConditionId，与PromotionId合起来可以定位到具体某一个优惠条件
	UniqueKey           string          `gorm:"<-:create"` // 由 TransactionId + PromotionId + ConditionId 经过hash得到的唯一标识
	ConditionCurrencyId int64           `gorm:"<-:create"` // 与ConditionCurrency.Id对应，表示该优惠条件的币种限制
	UserId              int64           `gorm:"<-:create"`
	Amount              decimal.Decimal `gorm:"<-:create"` // 优惠金额
	Currency            string          `gorm:"<-:create"`
	Key                 int32           `gorm:"<-:create"` // 活动类型
	Source              int             `gorm:"<-:create"` // 奖金来源 1: 邀请活动 作为推荐人 邀请的 被推荐人 达标给予的奖励 2: 邀请活动 作为被推荐人 充值/下注达到标准得到的活动金
	CompanyId           int64           `gorm:"<-:create"` // 公司Id
	Extra               datatypes.JSONType[PromotionTransactionExtra]
	NewUniqueKey        string `gorm:"->;column:new_unique_key"` //新的唯一标识

	// Status 取值见 promEnum.PromotionTransactionStatus*：0=pending(只 insert), 1=granted(grpc 成功), 2=failed(已软删)
	// 使用指针 + DB default 1，让 deposit/signIn 之外的 create 入口（register/invite/lucky/subscriber 等）不传 nil
	// 时自动落库为 1（granted），无需逐处显式赋值；deposit/signIn 在状态机入口显式塞 Int8Ptr(0)
	Status *int8 `gorm:"default:1"`

	AutoTimeStamp
}

func (d *PromotionTransaction) TableName() string {
	return TableNamePromotionTransaction
}

func (d *PromotionTransaction) BeforeCreate(tx *gorm.DB) error {
	//对promotion做快照
	var data PromotionTransactionExtra
	if d.PromotionId > 0 {
		promotion := Promotion{}
		tx.Model(&Promotion{}).Unscoped().Where("id=?", d.PromotionId).First(&promotion)
		if promotion.Id != 0 {
			data = d.Extra.Data()
			data.PromotionSnapshot = &promotion
		}
	}

	data.NewUniqueKey = d.NewUniqueKey
	d.Extra = datatypes.NewJSONType(data)

	return nil
}

func (d *PromotionTransaction) GetUniqueKey() string {
	if d.UniqueKey != "" {
		return d.UniqueKey
	}

	md5 := md5.New()
	md5.Write([]byte(fmt.Sprintf("%s_%d_%d", d.TransactionId, d.PromotionId, d.ConditionId)))
	hash := hex.EncodeToString(md5.Sum(nil))
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hash[0:8],
		hash[8:12],
		hash[12:16],
		hash[16:20],
		hash[20:32],
	)
}

func (d *PromotionTransaction) GetNewUniqueKey() string {
	return idMaker.GenerateOrderId(d.CompanyId, idMaker.Promotion, d.GetUniqueKey())
}

func (d *PromotionTransaction) GetNewUniqueKeyWithPrefix(prefix, timezone string) string {
	return idMaker.GenerateOrderIdNumberWithPrefix(prefix, timezone)
}

func ParseUniqueKey(uniqueKey string) (transactionId string, promotionId, conditionId int64, err error) {
	parts := strings.Split(uniqueKey, "_")
	if len(parts) != 3 {
		err = fmt.Errorf("invalid uniqueKey: %s", uniqueKey)
		return
	}
	transactionId = parts[0]
	promotionId, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return
	}
	conditionId, err = strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return
	}
	return
}

type PromotionTransactionExt struct {
	UserId      int64           `json:"user_id,omitempty"`
	Currency    string          `json:"currency"`
	TotalAmount decimal.Decimal `json:"total_amount"`
}

type PromotionTransactionCountExt struct {
	PromotionId int64 `json:"promotionId"`
	Count       int64 `json:"count"`
}

package types

import (
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
)

type AbstractPromotionCondition interface {
	GetPromotionRequireAmountFlowMultiplier() int32
}

type AbstractPromotion interface {
	GetMode() promotion.PromotionMode
	GetJoin() promotion.PromotionJoinType
}

type AbstractPromotionCreate interface {
	GetGameTypes() []*promotion.GameTypeCreate
}

type AbstractPromotionUpdate interface {
	GetGameTypes() []*promotion.GameTypeUpdate
}

type ParentPromotion interface {
	GetPromotion() *model.Promotion
}

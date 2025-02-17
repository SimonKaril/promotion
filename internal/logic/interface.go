package logic

import (
	"context"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
)

type Logic interface {
	GetCtx() context.Context
	GetSvcCtx() *svc.ServiceContext
	Errorf(string, ...any)
	Infof(string, ...any)
}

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

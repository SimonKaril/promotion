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
}

type PromotionRequireFlowMultiplier interface {
	GetPromotionRequireAmountFlowMultiplier() int32
}

type PromotionMode interface {
	GetMode() promotion.PromotionMode
	GetJoinType() promotion.PromotionJoinType
	GetKey() promotion.PromotionType
}

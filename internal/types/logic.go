package types

import (
	"context"
	"git.168tzi.com/cash/promotion/internal/svc"
)

type Logic interface {
	GetCtx() context.Context
	GetSvcCtx() *svc.ServiceContext
	Errorf(string, ...any)
	Infof(string, ...any)
}

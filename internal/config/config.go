package config

import (
	"git.168tzi.com/cash/common/database/gorm"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	MysqlConfig gorm.MysqlConfig
	Kafka       Kafka
	GamesRpc    zrpc.RpcClientConf
	FinanceRpc  zrpc.RpcClientConf
	UsersRpc    zrpc.RpcClientConf
	CashFlowRpc zrpc.RpcClientConf
}

type Kafka struct {
	Address []string
}

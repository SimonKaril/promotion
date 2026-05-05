package config

import (
	"git.168tzi.com/cash/common/database/gorm"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	MysqlConfig         gorm.MysqlConfig
	MysqlReadConfigs    gorm.MysqlReadConfig
	DBResolverConfig    gorm.DBResolverConfig
	Kafka               Kafka
	GamesRpc            zrpc.RpcClientConf
	FinanceRpc          zrpc.RpcClientConf
	UsersRpc            zrpc.RpcClientConf
	UserGroupRpc        zrpc.RpcClientConf
	CashFlowRpc         zrpc.RpcClientConf
	ExternalActivityRpc zrpc.RpcClientConf
	SystemRpc           zrpc.RpcClientConf
	Temporal            Temporal
	Cronjob             Cronjob
}

type Kafka struct {
	Address []string
}

type Temporal struct {
	HostPort  string
	Namespace string
}

type Cronjob struct {
	LuckyWheelAutoSpin string
	SignInAutoGenerate string
	SignInFastGenerate bool
}

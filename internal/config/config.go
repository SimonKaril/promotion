package config

import (
	"git.168tzi.com/cash/common/database/gorm"
	"git.168tzi.com/cash/common/monitoring"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	SentryConfig        monitoring.SentryConfig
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

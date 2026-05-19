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
	MsgCenterRpc        zrpc.RpcClientConf
	Temporal            Temporal
	Cronjob             Cronjob
	S3Config            S3Config
}

type Kafka struct {
	Address []string
}

type Temporal struct {
	HostPort  string
	Namespace string
}

type Cronjob struct {
	LuckyWheelAutoSpin  string
	SignInAutoGenerate  string
	BulkRewardsGenerate string
	SignInFastGenerate  bool
}

type S3Config struct {
	DownloadDomain string // 下载域名（如：https://dev-media.tzi789.com）
}

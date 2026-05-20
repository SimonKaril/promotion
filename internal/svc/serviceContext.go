package svc

import (
	"database/sql"

	"git.168tzi.com/cash/common/database/gorm"
	"git.168tzi.com/cash/common/idMaker"

	"git.168tzi.com/cash/common/mq/kafka"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/promotion/dao"
	"git.168tzi.com/cash/promotion/dao/cache"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/base"
	"git.168tzi.com/cash/promotion/internal/config"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
	"go.temporal.io/sdk/client"
	"gorm.io/plugin/dbresolver"
)

type ServiceContext struct {
	Config       config.Config
	Dao          db.DaoManager
	Cache        cache.DaoManager
	GamesCli     zrpc.Client
	FinanceCli   zrpc.Client
	UsersCli     zrpc.Client
	UserGroupCli zrpc.Client
	CashFlowCli  zrpc.Client
	ActivityCli  zrpc.Client
	SystemCli    zrpc.Client
	MsgCenterCli zrpc.Client
	Kafka        broker.Broker
	RDLSource    *dao.RDLSource
	TemporalCli  client.Client

	// InviteWakeCh 用于让 subscriber 早唤醒 invite scheduler：
	// 当 invite 待处理队列大小越过阈值时，subscriber 做一次非阻塞 send，
	// scheduler 主循环 select 同时监听 time.After 与该 channel，先到先 run。
	// 缓冲 1 + 非阻塞 send：多个突发信号会被合并成一次唤醒，避免重复 runOnce。
	InviteWakeCh chan struct{}
}

// TryWakeInvitePromotion 给 invite scheduler 发一次非阻塞早触发信号。
// channel 已满时直接 drop，因为已有一次唤醒 pending；不需要叠加。
func (s *ServiceContext) TryWakeInvitePromotion() {
	select {
	case s.InviteWakeCh <- struct{}{}:
	default:
	}
}

func NewServiceContext(c config.Config) *ServiceContext {
	// 初始化自然语言配置
	base.NaturalLangInit()
	_conn, err := gorm.ConnectWithResolverAndPolicy(&c.MysqlConfig, &c.MysqlReadConfigs, &c.DBResolverConfig)
	if err != nil {
		logx.Errorf("mysql connection err(%+v)", err)
		panic(0)
	}
	writeDB, err := _conn.Clauses(dbresolver.Write).DB()
	if err != nil {
		logx.Errorf("write mysql connection err(%+v)", err)
		panic(0)
	}
	if err = writeDB.Ping(); err != nil {
		logx.Errorf("write db ping err(%+v)", err)
	}
	for _, dsn := range c.MysqlReadConfigs.DataSource {
		readDB, err := sql.Open("mysql", dsn)
		if err != nil {
			logx.Errorf("read db connection err(%+v)", err)
			panic(0)
		}
		if err = readDB.Ping(); err != nil {
			logx.Errorf("read db ping err(%+v)", err)
		}
		_ = readDB.Close()
	}
	conn := *_conn

	daoManager := db.NewDaoManager(conn)

	gamesCli, err := zrpc.NewClient(c.GamesRpc)
	if err != nil {
		logx.Errorf("games rpc err(%+v)", err)
		panic(0)
	}

	financeCli, err := zrpc.NewClient(c.FinanceRpc)
	if err != nil {
		logx.Errorf("finance rpc err(%+v)", err)
		panic(0)
	}

	usersCli, err := zrpc.NewClient(c.UsersRpc)
	if err != nil {
		logx.Errorf("users rpc err(%+v)", err)
		panic(0)
	}

	cashFlowCli, err := zrpc.NewClient(c.CashFlowRpc)
	if err != nil {
		logx.Errorf("cashFlow rpc err(%+v)", err)
		panic(0)
	}

	userGroupCli, err := zrpc.NewClient(c.UserGroupRpc)
	if err != nil {
		logx.Errorf("usersGroup rpc err(%+v)", err)
		panic(0)
	}

	activityCli, err := zrpc.NewClient(c.ExternalActivityRpc)
	if err != nil {
		logx.Errorf("activity rpc err(%+v)", err)
		panic(0)
	}

	systemCli, err := zrpc.NewClient(c.SystemRpc)
	if err != nil {
		logx.Errorf("system rpc err(%+v)", err)
		panic(0)
	}

	msgCenterCli, err := zrpc.NewClient(c.MsgCenterRpc)
	if err != nil {
		logx.Errorf("system rpc err(%+v)", err)
		panic(0)
	}

	redisCli, err := redis.NewRedis(c.Redis.RedisConf)
	if err != nil || !redisCli.Ping() {
		logx.Errorf("redis connect err(%+v)", err)
		panic(0)
	}

	rdsCli := cache.NewDaoManager(*redisCli)
	rdlSource := dao.NewRDLSource(redisCli)

	kafkaBroker, err := kafka.NewKafkaBroker(c.Kafka.Address, kafka.PttRandom, kafka.CnmNewest)
	if err != nil {
		logx.Errorf("init kafka broker err (%v)", err)
		panic(0)
	}

	cli, err := client.Dial(client.Options{
		HostPort:  c.Temporal.HostPort,
		Namespace: c.Temporal.Namespace,
	})
	if err != nil {
		logx.Errorf("Unable to create Temporal client (%+v)", err)
		panic(0)
	}

	machineID, err := rdsCli.Incr(idMaker.MachineIDRedisKey)
	if err != nil {
		panic(err)
	}
	err = idMaker.InitSnowflake(machineID % 1024)
	if err != nil {
		panic(err)
	}

	return &ServiceContext{
		Config:       c,
		Dao:          daoManager,
		Cache:        rdsCli,
		GamesCli:     gamesCli,
		FinanceCli:   financeCli,
		UsersCli:     usersCli,
		UserGroupCli: userGroupCli,
		CashFlowCli:  cashFlowCli,
		ActivityCli:  activityCli,
		RDLSource:    rdlSource,
		Kafka:        kafkaBroker,
		TemporalCli:  cli,
		SystemCli:    systemCli,
		MsgCenterCli: msgCenterCli,
		InviteWakeCh: make(chan struct{}, 1),
	}
}

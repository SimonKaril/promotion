package main

import (
	"flag"
	"fmt"
	"log"

	"git.168tzi.com/cash/common/monitoring"
	"git.168tzi.com/cash/common/rpc/interceptor/rpcserver"
	"git.168tzi.com/cash/promotion/internal/config"
	"git.168tzi.com/cash/promotion/internal/middleware"
	"git.168tzi.com/cash/promotion/internal/server"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/scheduledTask"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/robfig/cron/v3"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/promotion.yaml", "the config file")


func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	ctx := svc.NewServiceContext(c)

	workers := workflows.Init(ctx)
	for _, w := range workers {
		err := w.Start()
		if err != nil {
			logx.Errorf("unable to start Worker (%+v)", err)
			panic(0)
		}
	}
	defer func() {
		for _, w := range workers {
			w.Stop()
		}
	}()

	scheduledTask.InitScheduledTask(ctx)

	cronJob := cron.New()
	_, _ = cronJob.AddFunc(c.Cronjob.LuckyWheelAutoSpin, func() {
		scheduledTask.LuckyWheelPromotionTask(ctx)
	})
	_, _ = cronJob.AddFunc(c.Cronjob.SignInAutoGenerate, func() {
		scheduledTask.SignInPromotionTask(ctx)
	})
	_, _ = cronJob.AddFunc(c.Cronjob.BulkRewardsGenerate, func() {
		scheduledTask.BulkRewardsPromotionTask(ctx)
	})
	cronJob.Start()

	mqHandler := subscriber.NewMQSubHandler(ctx)
	mqHandler.Subscriber()

	c.MustSetUp()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		promotion.RegisterPromotionServer(grpcServer, server.NewPromotionServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})

	flushSentry, err := monitoring.SetupSentry(c.SentryConfig)
	if err != nil {
		log.Fatalf("sentry init failed: %v", err)
	}
	defer flushSentry()

	s.AddUnaryInterceptors(rpcserver.MetadataInterceptor, middleware.NewSanitizeUnaryInterceptor())
	defer s.Stop()
	logx.DisableStat()
	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)

	s.Start()
}

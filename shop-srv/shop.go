// Viper 集成后的 main 入口：
// 原来使用 flag + conf.MustLoad 的方式已被 config.LoadConfig 替代。
// LoadConfig 内部使用 viper，支持 SHOPSRV_* 环境变量覆盖 yaml 配置。
// zrpc.RpcServerConf 已内置 Redis，无需在 Config 中额外声明。
// 不再依赖 "flag" 和 "github.com/zeromicro/go-zero/core/conf"。

package main

import (
	"fmt"

	"shop-srv/internal/config"
	"shop-srv/internal/pb/shop"
	"shop-srv/internal/server"
	"shop-srv/internal/svc"

	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	// 两阶段加载：先读 bootstrap.yaml 获取 Nacos 地址 → 连 Nacos 拉配置
	// Nacos 不可用时自动降级到 etc/shop.yaml
	c, err := config.LoadConfig("etc/bootstrap.yaml", "etc/shop.yaml")
	if err != nil {
		panic(err)
	}

	// LoadConfig 返回 *Config，NewServiceContext 需要值类型，用 *c 解引用
	ctx := svc.NewServiceContext(*c)

	// c.RpcServerConf 是内嵌值类型，直接传递（内含 Redis 配置）
	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		shop.RegisterShopServiceServer(grpcServer, server.NewShopServiceServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}

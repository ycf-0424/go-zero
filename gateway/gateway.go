// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1
//
// Viper 集成后的 main 入口：
// 原来使用 flag + conf.MustLoad 的方式已被 config.LoadConfig 替代。
// - 不再需要 "flag" 和 "github.com/zeromicro/go-zero/core/conf" 依赖
// - 配置路径直接硬编码为 "etc/gateway.yaml"，简化启动命令
// - LoadConfig 返回 (*Config, error)，可自行决定错误处理策略（此处选择 panic）
// - LoadConfig 内部使用 viper，支持通过 GATEWAY_* 环境变量覆盖 yaml 配置

package main

import (
	"fmt"

	"gateway/internal/config"
	"gateway/internal/handler"
	"gateway/internal/svc"

	"github.com/zeromicro/go-zero/rest"
)

func main() {
	// 两阶段加载：先读 bootstrap.yaml 获取 Nacos 地址 → 连 Nacos 拉配置
	// Nacos 不可用时自动降级到 etc/gateway.yaml
	c, err := config.LoadConfig("etc/bootstrap.yaml", "etc/gateway.yaml")
	if err != nil {
		panic(err)
	}

	// c 是 *Config 指针，RestConf 是内嵌值类型，直接传 c.RestConf
	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// NewServiceContext 需要 Config 值类型，使用 *c 解引用
	ctx := svc.NewServiceContext(*c)
	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}

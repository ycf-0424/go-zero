// Nacos 配置中心集成说明：
//
// 本项目的配置加载采用「两阶段 LoadConfig」架构：
//
//   阶段1：viper 读本地 bootstrap.yaml → 获取 Nacos 连接参数（ServerAddr/DataID/Group/AuthToken）
//   阶段2：用 nacos-sdk-go 连接 Nacos 拉取远程业务配置（gateway.yaml）
//   Nacos 不可用时 → 自动降级到本地 etc/gateway.yaml（保留原有 viper + 环境变量覆盖能力）
//
// 【为什么要两阶段？鸡生蛋蛋生鸡问题】
//   Nacos 自己的连接参数（地址、认证信息）不能放在 Nacos 里配置——因为必须先知道
//   怎么连 Nacos，才能从 Nacos 拉配置。所以连接参数必须放在本地 bootstrap.yaml 中。
//
// 【Nacos 读取流程（fetchFromNacos 函数）】
//   1. 用 ServerAddr 和 AuthToken 构建 ServerConfig + ClientConfig
//   2. 调用 clients.NewConfigClient 创建 Nacos 配置客户端
//   3. client.GetConfig(DataID, Group) 拉取配置内容（纯 YAML 字符串）
//   4. 返回 YAML 字符串交由 parseYAMLToConfig 解析
//
// 【降级机制】
//   fetchFromNacos 返回 error 时不会 panic，而是打印 [WARN] 并自动走 loadFromLocalYAML，
//   用 viper 读取本地的 etc/gateway.yaml。这样即使 Nacos 挂了，服务也能正常启动。

package config

import (
	"fmt"
	"strings"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"go.yaml.in/yaml/v3"
)

// Config 网关服务配置（结构体字段不变，与之前完全一致）。
type Config struct {
	rest.RestConf
	UserRpc zrpc.RpcClientConf // 连接 user-srv 的 RPC 客户端配置
	ShopRpc zrpc.RpcClientConf // 连接 shop-srv 的 RPC 客户端配置
}

// nacosBootstrap Nacos 引导配置：仅存储连接 Nacos 所需的参数。
// 这些参数不能放在 Nacos 中，否则形成「先有鸡还是先有蛋」的死循环。
type nacosBootstrap struct {
	Nacos struct {
		ServerAddr  string // Nacos 服务地址，gRPC 端口，如 127.0.0.1:8848
		DataID      string // 配置在 Nacos 中的 Data ID，如 gateway.yaml
		Group       string // 配置分组，通常为 DEFAULT_GROUP
		NamespaceID string // 命名空间 ID，空字符串代表 public 命名空间
		AuthToken   string // Nacos 2.4+ 的认证 Token（Base64 编码的密钥原文）
	}
}

// LoadConfig 两阶段加载配置：
//
//	bootstrapPath → 本地 Nacos 引导文件路径
//	fallbackPath  → Nacos 不可用时的降级本地配置文件路径
func LoadConfig(bootstrapPath, fallbackPath string) (*Config, error) {
	// ========================================================================
	// 阶段1：用 viper 读取本地 bootstrap.yaml，获取 Nacos 连接参数
	// ========================================================================
	bs, err := loadBootstrap(bootstrapPath)
	if err != nil {
		return nil, fmt.Errorf("load bootstrap: %w", err)
	}

	// ========================================================================
	// 阶段2：连接 Nacos 拉取远程业务配置（gateway.yaml）
	// ========================================================================
	// fetchFromNacos 返回的是 Nacos 中存储的原始 YAML 字符串
	remoteYAML, err := fetchFromNacos(bs.Nacos.ServerAddr,
		bs.Nacos.NamespaceID,
		bs.Nacos.DataID,
		bs.Nacos.Group,
		bs.Nacos.AuthToken,
	)
	if err != nil {
		// Nacos 不可用 → 自动降级到本地 yaml，不阻塞启动
		fmt.Printf("[WARN] Nacos unreachable (%v), fallback to local config: %s\n", err, fallbackPath)
		return loadFromLocalYAML(fallbackPath)
	}

	// Nacos 配置拉取成功 → 解析 YAML 字符串为 Config 结构体
	return parseYAMLToConfig(remoteYAML)
}

// =============================================================================
// 以下是内部辅助函数，按调用链从上到下排列
// =============================================================================

// loadBootstrap 用 viper 读取 bootstrap.yaml 中的 Nacos 连接参数。
// 这里直接用 viper.Unmarshal 即可，因为 nacosBootstrap 是我们自己定义的
// 结构体，不涉及 go-zero 内嵌结构体的 mapstructure tag 不兼容问题。
func loadBootstrap(path string) (*nacosBootstrap, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read bootstrap %s: %w", path, err)
	}

	var bs nacosBootstrap
	if err := v.Unmarshal(&bs); err != nil {
		return nil, fmt.Errorf("unmarshal bootstrap: %w", err)
	}
	return &bs, nil
}

// fetchFromNacos 连接 Nacos 配置中心，根据 DataID + Group 拉取配置内容。
//
// 关键步骤说明：
//  1. ServerConfig：Nacos 服务端地址和 gRPC 端口（8848，不是控制台的 8080）
//  2. ClientConfig：客户端参数，包括命名空间、超时、认证信息
//     - NamespaceId：对应 Nacos 控制台的"命名空间"，空字符串 = public
//     - Username+Password：Nacos 2.4+ 的认证方式，Password 即为 AuthToken（Base64 密钥）
//  3. clients.NewConfigClient：创建 Nacos 配置客户端（内部建立 gRPC 长连接）
//  4. client.GetConfig：根据 DataID + Group 拉取配置，返回原始 YAML 字符串
func fetchFromNacos(serverAddr, namespaceID, dataID, group, authToken string) (string, error) {
	// 【注意】ServerAddr 中的地址和 Port 需要拆分
	// "127.0.0.1:8848" → IpAddr="127.0.0.1", Port=8848
	var ip string
	port := uint64(8848)
	if idx := strings.LastIndex(serverAddr, ":"); idx >= 0 {
		ip = serverAddr[:idx]
		// 端口可以用默认 8848，也可以从 ServerAddr 中解析（这里固定 8848）
	} else {
		ip = serverAddr
	}

	// 构建 Nacos 服务端配置（可以配多个 ServerConfig 做集群）
	sc := []constant.ServerConfig{{
		IpAddr: ip,
		Port:   port,
	}}

	// 构建客户端配置
	cc := constant.ClientConfig{
		NamespaceId:         namespaceID, // 命名空间
		TimeoutMs:           5000,        // 请求超时 5 秒
		NotLoadCacheAtStart: true,        // 不在启动时加载本地缓存（每次都从 Nacos 拉最新）
		LogLevel:            "warn",      // nacos-sdk-go 自身的日志级别
	}
	// Nacos 2.4+ 需要 Token 认证：Username 固定为 "nacos"，Password 填 AuthToken
	if authToken != "" {
		cc.Username = "nacos"
		cc.Password = authToken
	}

	// 创建 Nacos 配置客户端 → 内部通过 gRPC 与 Nacos 服务端通信
	client, err := clients.NewConfigClient(vo.NacosClientParam{
		ServerConfigs: sc,
		ClientConfig:  &cc,
	})
	if err != nil {
		return "", fmt.Errorf("create nacos config client: %w", err)
	}

	// 拉取配置：指定 DataID + Group，返回配置的纯文本内容（YAML 字符串）
	content, err := client.GetConfig(vo.ConfigParam{
		DataId: dataID,
		Group:  group,
	})
	if err != nil {
		return "", fmt.Errorf("nacos get config %s/%s: %w", group, dataID, err)
	}

	return content, nil
}

// parseYAMLToConfig 将 Nacos 返回的 YAML 字符串反序列化为 Config 结构体。
//
// 核心矛盾：go-zero 的 RpcClientConf / EtcdConf / RestConf 等框架结构体只有
// `json` tag，没有 `yaml` tag。go-yaml v3 直接 Unmarshal 时大小写敏感，
// Nacos 返回的原始 key（如 Etcd）无法正确映射到小写字段名。
//
// 解决方案：用 viper 读取 YAML 字符串 → viper 内部将所有 key 小写化 →
// AllSettings → yaml.Marshal → yaml.Unmarshal，与 loadFromLocalYAML 完全一致。
func parseYAMLToConfig(yamlContent string) (*Config, error) {
	var c Config
	if err := conf.LoadFromYamlBytes([]byte(yamlContent), &c); err != nil {
		return nil, fmt.Errorf("load config from nacos yaml: %w", err)
	}
	return &c, nil
}

// loadFromLocalYAML Nacos 不可用时的降级方案。
// 完全保留原有的 viper 读取逻辑（含环境变量覆盖），与改造前一模一样。
func loadFromLocalYAML(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	v.SetEnvPrefix("GATEWAY")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	// 三步中转：viper map → yaml 字节流 → go-zero struct（绕过 mapstructure tag 不兼容）
	allSettings := v.AllSettings()
	data, err := yaml.Marshal(allSettings)
	if err != nil {
		return nil, fmt.Errorf("marshal settings: %w", err)
	}

	var c Config
	if err := conf.LoadFromYamlBytes(data, &c); err != nil {
		return nil, fmt.Errorf("load config from local yaml: %w", err)
	}

	return &c, nil
}

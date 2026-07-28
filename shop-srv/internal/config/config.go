// Nacos 配置中心集成说明：
// 配置加载采用「两阶段 LoadConfig」架构：
//   阶段1：viper 读本地 bootstrap.yaml → 获取 Nacos 连接参数
//   阶段2：用 nacos-sdk-go 连接 Nacos 拉取远程业务配置（shop-srv.yaml）
//   Nacos 不可用时 → 自动降级到本地 etc/shop.yaml
// 详见 gateway/internal/config/config.go 中的完整注释。

package config

import (
	"fmt"
	"strings"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/zrpc"
	"go.yaml.in/yaml/v3"
)

// Config shop-srv（商品服务）最终运行配置。
// 该结构体必须与 Nacos 中的 shop-srv.yaml、以及本地 fallback 配置文件保持字段一致。
type Config struct {
	zrpc.RpcServerConf
	MySQL struct {
		DataSource string // MySQL 连接字符串。
	}
}

// nacosBootstrap Nacos 引导配置：仅存储连接 Nacos 所需的参数。
// 注意：这里不是完整业务配置，只负责告诉服务去哪里读取远程配置。
type nacosBootstrap struct {
	Nacos struct {
		ServerAddr  string // Nacos 服务地址，例如 127.0.0.1:8848。
		DataID      string // Nacos 配置的 Data ID，例如 shop-srv.yaml。
		Group       string // Nacos 配置分组，通常为 DEFAULT_GROUP。
		NamespaceID string // Nacos 命名空间 ID，用于区分 dev/test/prod 等环境。
		AuthToken   string // 可选鉴权信息；为空时不启用用户名密码。
	}
}

// LoadConfig 两阶段加载：bootstrapPath → Nacos → fallbackPath（降级）。
// bootstrapPath 只读取 Nacos 连接参数；真正的业务配置优先从 Nacos 拉取。
// 当 Nacos 不可用或读取失败时，自动降级读取 fallbackPath 指向的本地 YAML。
func LoadConfig(bootstrapPath, fallbackPath string) (*Config, error) {
	bs, err := loadBootstrap(bootstrapPath)
	if err != nil {
		return nil, fmt.Errorf("load bootstrap: %w", err)
	}

	// 使用 bootstrap.yaml 中的连接参数访问 Nacos 配置中心。
	remoteYAML, err := fetchFromNacos(bs.Nacos.ServerAddr,
		bs.Nacos.NamespaceID,
		bs.Nacos.DataID,
		bs.Nacos.Group,
		bs.Nacos.AuthToken,
	)
	if err != nil {
		fmt.Printf("[WARN] Nacos unreachable (%v), fallback to local config: %s\n", err, fallbackPath)
		return loadFromLocalYAML(fallbackPath)
	}

	return parseYAMLToConfig(remoteYAML)
}

// loadBootstrap 读取本地 bootstrap.yaml，并解析出 Nacos 连接配置。
// 这里使用 viper 是因为 bootstrap 属于本地启动配置，允许后续扩展本地读取策略。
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

// fetchFromNacos 根据 bootstrap 配置连接 Nacos，并拉取指定 group/dataID 的 YAML 内容。
func fetchFromNacos(serverAddr, namespaceID, dataID, group, authToken string) (string, error) {
	var ip string

	// 当前约定 Nacos 使用默认 8848 端口；serverAddr 中如带端口，只取 IP 部分。
	// 如果后续需要支持非 8848 端口，可以在这里解析端口并覆盖 port。
	port := uint64(8848)
	if idx := strings.LastIndex(serverAddr, ":"); idx >= 0 {
		ip = serverAddr[:idx]
	} else {
		ip = serverAddr
	}

	sc := []constant.ServerConfig{{
		IpAddr: ip,
		Port:   port,
	}}

	cc := constant.ClientConfig{
		NamespaceId:         namespaceID,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,   // 启动时不读取 SDK 本地缓存，避免拿到过期配置。
		LogLevel:            "warn", // 降低 SDK 日志噪音，保留必要告警。
	}
	if authToken != "" {
		// 当前项目把 AuthToken 当作 Nacos 密码使用，用户名固定为 nacos。
		cc.Username = "nacos"
		cc.Password = authToken
	}

	client, err := clients.NewConfigClient(vo.NacosClientParam{
		ServerConfigs: sc,
		ClientConfig:  &cc,
	})
	if err != nil {
		return "", fmt.Errorf("create nacos config client: %w", err)
	}

	content, err := client.GetConfig(vo.ConfigParam{
		DataId: dataID,
		Group:  group,
	})
	if err != nil {
		return "", fmt.Errorf("nacos get config %s/%s: %w", group, dataID, err)
	}

	return content, nil
}

// parseYAMLToConfig 将 Nacos 返回的 YAML 文本解析成 go-zero 的 Config。
func parseYAMLToConfig(yamlContent string) (*Config, error) {
	var c Config
	if err := conf.LoadFromYamlBytes([]byte(yamlContent), &c); err != nil {
		return nil, fmt.Errorf("load config from nacos yaml: %w", err)
	}
	return &c, nil
}

// loadFromLocalYAML 在 Nacos 不可用时读取本地 fallback 配置文件。
// 这里保留 viper 的环境变量覆盖能力，例如 SHOPSRV_MYSQL_DATASOURCE。
func loadFromLocalYAML(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	v.SetEnvPrefix("SHOPSRV")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	// viper 合并文件和环境变量后，再转回 YAML，统一交给 go-zero 的 conf 解析。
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

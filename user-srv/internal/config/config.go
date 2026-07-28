// Nacos 配置中心集成说明：
//
// 本项目的配置加载采用「两阶段 LoadConfig」架构：
//   阶段1：viper 读本地 bootstrap.yaml → 获取 Nacos 连接参数
//   阶段2：用 nacos-sdk-go 连接 Nacos 拉取远程业务配置（user-srv.yaml）
//   Nacos 不可用时 → 自动降级到本地 etc/user.yaml
//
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

// Config user-srv（用户服务）配置。
type Config struct {
	zrpc.RpcServerConf
	MySQL struct {
		DataSource string // MySQL 连接字符串
	}
	JWT struct {
		Secret string // JWT 签名密钥
		Expire int64  // JWT 过期时间（秒）
	}
}

// nacosBootstrap Nacos 引导配置：仅存储连接 Nacos 所需的参数。
type nacosBootstrap struct {
	Nacos struct {
		ServerAddr  string // 如 127.0.0.1:8848
		DataID      string // Nacos 中配置的 Data ID
		Group       string // 配置分组
		NamespaceID string // 命名空间 ID
		AuthToken   string // Nacos 2.4+ 认证 Token
	}
}

// LoadConfig 两阶段加载：bootstrapPath → Nacos → fallbackPath（降级）。
func LoadConfig(bootstrapPath, fallbackPath string) (*Config, error) {
	bs, err := loadBootstrap(bootstrapPath) //调用 loadBootstrap 函数读取引导配置文件 nacos 的配置文件
	if err != nil {
		return nil, fmt.Errorf("load bootstrap: %w", err)
	}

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

func fetchFromNacos(serverAddr, namespaceID, dataID, group, authToken string) (string, error) {
	var ip string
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
		NotLoadCacheAtStart: true,
		LogLevel:            "warn",
	}
	if authToken != "" {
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

func parseYAMLToConfig(yamlContent string) (*Config, error) {
	fmt.Printf("[DEBUG] Nacos raw YAML:\n%s\n", yamlContent)

	var c Config
	if err := conf.LoadFromYamlBytes([]byte(yamlContent), &c); err != nil {
		return nil, fmt.Errorf("load config from nacos yaml: %w", err)
	}

	fmt.Printf("[DEBUG] Full Config: %+v\n", c)
	fmt.Printf("[DEBUG] RpcServerConf: %+v\n", c.RpcServerConf)
	fmt.Printf("[DEBUG] MySQL: %+v\n", c.MySQL)
	fmt.Printf("[DEBUG] JWT: %+v\n", c.JWT)
	return &c, nil
}

func loadFromLocalYAML(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	v.SetEnvPrefix("USERSRV")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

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

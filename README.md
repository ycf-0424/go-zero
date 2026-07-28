# 一.微服务

## 1. 创建服务目录，初始化 go module 工程

- 方法一：直接新建proto文件进行定义
- 方法二：使用命令生成
-  `mkdir <文件名>` -> `cd <文件名>` -> `go mod init <文件名>`

## 2.根据 proto 生成 gRPC 服务

```bash
- goctl rpc protoc user.proto --go_out=./internal/pb --go-grpc_out=./internal/pb --zrpc_out=. --style goZero
```

## 3.读取数据库表

```text
- goctl model mysql datasource -url "root:666666@tcp(127.0.0.1:3306)/zero" -table "users" -dir internal/model --style goZero
```

## 4.添加配置

```bash
 MySQL:
  DataSource: "root:666666@tcp(127.0.0.1:3306)/zero"

JWT:
  Secret: "your-secret-key-here" #签名秘钥
  Expire: 86400  #过期时间
```

## 5.在svc注入数据库操作模型

![img.png](img.png)

## 6.在config层添加mysql连接

![img_11.png](img_11.png)

## 7.更改yaml文件配置

![img_2.png](img_2.png)

## 8.启动user服务

`go run user.go`

# 二.网关层

## 1.新建网关层框架
`goctl api new gateway`

## 2.修改网关层api文件

请求跟响应跟服务层对应，设置get/post，和路由
![img_4.png](img_4.png)

## 3.修改api文件之后使用命令更新网关层

`goctl api go -api gateway.api -dir .`
> 注意：该命令会覆盖 `etc/gateway.yaml`，需手动补回服务层连接配置

## 4.修改gateway.yaml添加服务层连接

![img_5.png](img_5.png)

## 5.扩展config.go增加UserRpc配置

![img_6.png](img_6.png)

## 6.go.mod模块直接引用user-srv代码

在 go.mod 中添加 `require user-srv` 和 `replace user-srv => ../user-srv`，然后执行：
```bash
go mod tidy
```
![img_7.png](img_7.png)
![img_8.png](img_8.png)

## 7.在svc注入UserService客户端

![img_11.png](img_11.png)

## 8.编写register和login的业务逻辑

![img_9.png](img_9.png)
![img_10.png](img_10.png)

## 9.启动网关

`go run gateway.go`

# 三.基础组件

## 1.启动 docker 组件

项目根目录已经添加 `docker-compose.yml`，里面包含 mysql、redis、etcd、nacos、kong 等服务。

```bash
docker compose up -d
```

## 2.查看组件是否启动成功

```bash
docker compose ps
```

> 注意：如果修改了 `docker-compose.yml` 或 `kong.yml`，需要重新启动对应容器。

```bash
docker compose restart kong
```

# 四.etcd 服务注册

## 1.rpc 服务添加 Etcd 配置

`user-srv/etc/user.yaml`

```yaml
Etcd:
  Hosts:
    - 127.0.0.1:2379
  Key: user.rpc
```

`shop-srv/etc/shop.yaml`

```yaml
Etcd:
  Hosts:
    - 127.0.0.1:2379
  Key: shop.rpc
```

## 2.网关通过 Etcd 发现 rpc 服务

`gateway/etc/gateway.yaml`

```yaml
UserRpc:
  Etcd:
    Hosts:
      - 127.0.0.1:2379
    Key: user.rpc

ShopRpc:
  Etcd:
    Hosts:
      - 127.0.0.1:2379
    Key: shop.rpc
```

> 注意：rpc 服务要先启动并注册到 etcd，gateway 才能通过 `Key` 找到服务。

# 五.Kong 网关

## 1.Kong 使用 DB-less 模式

项目根目录的 `kong.yml` 定义 Kong 转发规则，`docker-compose.yml` 会挂载到容器内：

```yaml
KONG_DATABASE: "off"
KONG_DECLARATIVE_CONFIG: /etc/kong/kong.yml
```

## 2.配置 Kong 转发到 go-zero 网关

`kong.yml` 中的 upstream 指向本机启动的 go-zero gateway：

```yaml
upstreams:
  - name: go-zero-gateway
    targets:
      - target: host.docker.internal:8888
```

> 注意：Kong 在 Docker 容器内运行，访问宿主机服务时使用 `host.docker.internal:8888`，不要写 `127.0.0.1:8888`。

## 3.通过 Kong 访问接口

先启动 rpc 服务，再启动 gateway，最后从 Kong 入口访问：

```bash
go run user.go
```

```bash
go run shop.go
```

```bash
go run gateway.go
```

Kong 入口：

`http://127.0.0.1:8000`

例如：

```bash
http://127.0.0.1:8000/api/v1/user/register
```

## 4.修改 kong.yml 后重启 Kong

```bash
docker compose restart kong
```

# 六.Viper 配置读取

## 1.入口文件更改配置加载方式

入口文件不再使用原来的 `flag + conf.MustLoad`，改成调用自己的 `LoadConfig`：

```go
c, err := config.LoadConfig("etc/bootstrap.yaml", "etc/user.yaml")
if err != nil {
    panic(err)
}
```

gateway、user-srv、shop-srv 都是同样思路，只是降级文件不同：

- gateway 降级到 `etc/gateway.yaml`
- user-srv 降级到 `etc/user.yaml`
- shop-srv 降级到 `etc/shop.yaml`

## 2.Viper 读取本地 yaml

```go
v := viper.New()
v.SetConfigFile(path)
v.SetConfigType("yaml")
```

## 3.支持环境变量覆盖

```go
v.SetEnvPrefix("USERSRV")
v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
v.AutomaticEnv()
```

> 注意：不同服务要使用不同前缀，例如 gateway 使用 `GATEWAY_*`，user-srv 使用 `USERSRV_*`，避免环境变量互相污染。

## 4.加载失败时降级到本地配置

如果远程配置中心不可用，继续读取本地 yaml，保证服务还能启动：

```text
bootstrap.yaml -> Nacos -> etc/user.yaml
```

# 七.Nacos 配置中心

## 1.添加 bootstrap.yaml

`bootstrap.yaml` 只保存 Nacos 连接参数，业务配置放到 Nacos 控制台。

```yaml
Nacos:
  ServerAddr: 127.0.0.1:8848
  DataID: user-srv.yaml
  Group: DEFAULT_GROUP
  NamespaceID: ""
  AuthToken: VGhpc0lzTXlDdXN0b21TZWNyZXRLZXkwMTIzNDU2Nzg=
```

gateway、user-srv、shop-srv 都有自己的 `etc/bootstrap.yaml`，只需要把 `DataID` 改成对应配置名：

- `gateway.yaml`
- `user-srv.yaml`
- `shop-srv.yaml`

## 2.连接 Nacos 拉取配置

加载流程：

- 先用 viper 读取本地 `bootstrap.yaml`
- 再用 nacos-sdk-go 连接 Nacos 拉取远程 yaml 配置
- 如果 Nacos 不可用，自动降级读取本地 `etc/user.yaml`、`etc/shop.yaml` 或 `etc/gateway.yaml`

> 注意：`ServerAddr` 使用 `127.0.0.1:8848`，`8080` 是 Nacos 控制台端口，不是服务发现/配置读取端口。

## 3.把业务配置写入 Nacos

打开 Nacos 控制台：

`http://127.0.0.1:8080`

新增配置时：

- Data ID 填 `gateway.yaml`、`user-srv.yaml` 或 `shop-srv.yaml`
- Group 填 `DEFAULT_GROUP`
- 配置格式选择 `YAML`
- 内容复制对应本地 `etc/*.yaml`

> 注意：Nacos 没有配置或者配置内容格式错误时，服务会降级到本地 yaml；如果本地 yaml 也有问题，服务才会启动失败。

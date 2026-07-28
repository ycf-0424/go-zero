package svc

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"shop-srv/internal/config"
	"shop-srv/internal/model"
)

type ServiceContext struct {
	Config    config.Config
	ShopModel model.ShopsModel
	Redis     *redis.Redis
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.MySQL.DataSource)
	return &ServiceContext{
		Config:    c,
		ShopModel: model.NewShopsModel(conn),
		Redis:     redis.MustNewRedis(c.Redis.RedisConf),
	}
}

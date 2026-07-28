// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package svc

import (
	"gateway/internal/config"
	"github.com/zeromicro/go-zero/zrpc"
	"shop-srv/shopservice"
	"user-srv/userservice"
)

type ServiceContext struct {
	Config      config.Config
	UserService userservice.UserService
	ShopService shopservice.ShopService
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:      c,
		UserService: userservice.NewUserService(zrpc.MustNewClient(c.UserRpc)),
		ShopService: shopservice.NewShopService(zrpc.MustNewClient(c.ShopRpc)),
	}
}

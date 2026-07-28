package svc

import (
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"user-srv/internal/config"
	"user-srv/internal/model"
)

type ServiceContext struct {
	Config    config.Config
	UserModel model.UsersModel
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.MySQL.DataSource)
	return &ServiceContext{
		Config:    c,
		UserModel: model.NewUsersModel(conn),
	}
}

package logic

import (
	"context"
	"fmt"
	"user-srv/internal/model"
	"user-srv/internal/pb/user"
	"user-srv/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/crypto/bcrypt"
)

type RegisterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRegisterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RegisterLogic {
	return &RegisterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RegisterLogic) Register(in *user.RegisterRequest) (*user.RegisterResponse, error) {
	// 1.检查邮箱是否已经注册
	email, _ := l.svcCtx.UserModel.FindOneByEmail(l.ctx, in.Email)
	//if err != nil && err != model.ErrNotFound {
	//	return nil, err
	//}
	if email != nil {
		return nil, fmt.Errorf("邮箱已被注册")
	}
	// 2. 密码哈希（bcrypt）
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	users := &model.Users{
		Name:     in.Name,
		Email:    in.Email,
		Password: string(hash),
		Gender:   0,
		Age:      0,
	}
	// 3.插入数据库
	insert, err := l.svcCtx.UserModel.Insert(l.ctx, users)
	if err != nil {
		return nil, err
	}

	// 4.获取刚才添加数据的自增id
	uid, _ := insert.LastInsertId()
	return &user.RegisterResponse{
		UserId: uid,
		Name:   users.Name,
	}, nil
}

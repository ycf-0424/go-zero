package logic

import (
	"context"
	"errors"
	"fmt"
	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
	"time"
	"user-srv/internal/model"
	"user-srv/internal/pb/user"
	"user-srv/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type LoginLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLoginLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginLogic {
	return &LoginLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *LoginLogic) Login(in *user.LoginRequest) (*user.LoginResponse, error) {
	// 1.查找邮箱是否注册
	users, err := l.svcCtx.UserModel.FindOneByEmail(l.ctx, in.Email)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, fmt.Errorf("邮箱不存在")
		}
		l.Logger.Errorf("查询用户失败: %v", err)
		return nil, fmt.Errorf("系统错误，请稍后重试")
	}
	if users == nil {
		return nil, fmt.Errorf("邮箱不存在")
	}

	// 2.哈希密码检验
	err = bcrypt.CompareHashAndPassword([]byte(users.Password), []byte(in.Password))
	if err != nil {
		return nil, fmt.Errorf("密码错误")
	}

	// 3. 签发 JWT
	//expire := l.svcCtx.Config.JWT.Expire
	// 3.1 打包用户数据
	claims := jwt.MapClaims{
		"uid":      users.Id,
		"username": users.Name,
		"email":    users.Email,
		"exp":      time.Now().Add(time.Duration(l.svcCtx.Config.JWT.Expire) * time.Second).Unix(),
		"iat":      time.Now().Unix(),
	}
	// 3.2 创建 token 对象
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	// 3.3 签名生成字符串
	tokenStr, err := token.SignedString([]byte(l.svcCtx.Config.JWT.Secret))
	if err != nil {
		l.Logger.Errorf("签发JWT失败: %v", err)
		return nil, fmt.Errorf("系统错误，请稍后重试")
	}
	return &user.LoginResponse{
		UserId: users.Id,
		Name:   users.Name,
		Token:  tokenStr,
	}, nil
}

package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"shop-srv/internal/model"

	"shop-srv/internal/pb/shop"
	"shop-srv/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type ShopLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewShopLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ShopLogic {
	return &ShopLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ShopLogic) Shop(in *shop.ShopAddReq) (*shop.ShopAddResp, error) {
	// 1.加锁，防止并发插入同名商品
	lock := redis.NewRedisLock(l.svcCtx.Redis, "shop:add:"+in.Name)
	lock.SetExpire(5)

	acquired, err := lock.Acquire()
	if err != nil || !acquired {
		return nil, fmt.Errorf("操作太频繁，请稍后重试")
	}
	defer lock.Release()

	// 2.查重：锁内查
	_, err = l.svcCtx.ShopModel.FindOneByName(l.ctx, in.Name)
	if err == nil {
		return nil, errors.New("商品已存在")
	}
	if !errors.Is(err, model.ErrNotFound) {
		return nil, fmt.Errorf("查询商品失败: %v", err)
	}

	// 3.插入
	shops := &model.Shops{Name: in.Name}
	insert, err := l.svcCtx.ShopModel.Insert(l.ctx, shops)
	if err != nil {
		return nil, fmt.Errorf("商品添加失败: %v", err)
	}
	uid, _ := insert.LastInsertId()

	// 4.回填Id保证数据完整，redis缓存
	shops.Id = uid
	key := fmt.Sprintf("shop:%d", uid)

	marshal, err := json.Marshal(shops)
	if err != nil {
		return nil, errors.New("数据转换失败")
	}

	if err = l.svcCtx.Redis.Set(key, string(marshal)); err != nil {
		return nil, errors.New("redis添加失败")
	}
	return &shop.ShopAddResp{Id: uid}, nil
}

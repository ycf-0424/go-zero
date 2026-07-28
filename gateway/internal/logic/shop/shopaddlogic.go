// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package shop

import (
	"context"
	"errors"
	"shop-srv/shopservice"

	"gateway/internal/svc"
	"gateway/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ShopAddLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewShopAddLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ShopAddLogic {
	return &ShopAddLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ShopAddLogic) ShopAdd(req *types.ShopAddReq) (resp *types.ShopAddResp, err error) {
	shop, err := l.svcCtx.ShopService.Shop(l.ctx, &shopservice.ShopAddReq{
		Name: req.Name,
	})
	if err != nil {
		return nil, errors.New("添加失败")
	}
	return &types.ShopAddResp{
		Id: shop.Id,
	}, nil
}

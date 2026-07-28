package model

import (
	"context"
	"fmt"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ ShopsModel = (*customShopsModel)(nil)

type (
	// ShopsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customShopsModel.
	ShopsModel interface {
		shopsModel
		withSession(session sqlx.Session) ShopsModel
		FindOneByName(ctx context.Context, name string) (*Shops, error)
	}

	customShopsModel struct {
		*defaultShopsModel
	}
)

// NewShopsModel returns a model for the database table.
func NewShopsModel(conn sqlx.SqlConn) ShopsModel {
	return &customShopsModel{
		defaultShopsModel: newShopsModel(conn),
	}
}

func (m *customShopsModel) withSession(session sqlx.Session) ShopsModel {
	return NewShopsModel(sqlx.NewSqlConnFromSession(session))
}
func (m *defaultShopsModel) FindOneByName(ctx context.Context, name string) (*Shops, error) {
	query := fmt.Sprintf("select %s from %s where `name` = ? limit 1", shopsRows, m.table)
	var resp Shops
	err := m.conn.QueryRowCtx(ctx, &resp, query, name)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

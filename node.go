package snowflake

import "context"

type NodeRegistry interface {
	Register(ctx context.Context, endpoint string) (id int, err error)
	Release(ctx context.Context, id int) (err error)
}

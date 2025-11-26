package registry

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	luaAcquire = `
if redis.call("EXISTS", KEYS[1]) == 0 then
	redis.call("SET", KEYS[1], ARGV[1])
	redis.call("EXPIRE", KEYS[1], ARGV[2])
	return 1
else
	return 0
end
`
	luaRenew = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
	redis.call("EXPIRE", KEYS[1], ARGV[2])
	return 1
else
	return 0
end`
)

type RedisRegistry struct {
	client  *redis.Client
	service string

	commonOption

	cancel context.CancelFunc
	done   <-chan struct{}
}

type RedisOption interface {
	applyRedisOption(*RedisRegistry)
}

func NewRedisRegistry(client *redis.Client, service string, opts ...RedisOption) *RedisRegistry {
	r := &RedisRegistry{client: client, service: service}
	r.init()
	for _, opt := range opts {
		opt.applyRedisOption(r)
	}
	return r
}

func (a *RedisRegistry) Register(ctx context.Context, endpoint string) (int, error) {
	if a.cancel != nil {
		return -1, fmt.Errorf("service %s cannot register twice", a.service)
	}
	start := rand.Intn(a.maxID + 1)
	for i := 0; i <= a.maxID; i++ {
		id := (start + i) % (a.maxID + 1)
		key := fmt.Sprintf("%s%s:workers:%d", a.prefix, a.service, id)

		res, err := a.client.Eval(ctx, luaAcquire, []string{key}, endpoint, a.ttl).Int()
		if err != nil {
			return -1, err
		}
		if res == 1 {
			go a.keepalive(ctx, key, endpoint)
			return id, nil
		}
	}
	return -1, fmt.Errorf("no available worker ID in range [0, %d]", a.maxID)
}

func (a *RedisRegistry) keepalive(ctx context.Context, key, endpoint string) {
	ctx, a.cancel = context.WithCancel(ctx)
	a.done = ctx.Done()
	var duration time.Duration
	if a.ttl > 5 {
		duration = time.Duration(a.ttl-5) * time.Second
	} else {
		duration = time.Second
	}

	defer a.client.Del(ctx, key)

	for {
		select {
		case <-time.After(duration):
			_ = a.renew(ctx, key, endpoint)
		case <-ctx.Done():
			return
		}
	}
}

func (a *RedisRegistry) renew(ctx context.Context, key, endpoint string) error {
	res, err := a.client.Eval(ctx, luaRenew, []string{key}, endpoint, a.ttl).Int()
	if err != nil {
		return err
	}
	if res == 0 {
		return fmt.Errorf("%s lost ownership", key)
	}
	return nil
}

func (a *RedisRegistry) Release(ctx context.Context) error {
	a.cancel()
	select {
	case <-a.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

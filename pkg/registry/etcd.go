package registry

import (
	"context"
	"fmt"
	"strings"
	"sync"

	clientv3 "go.etcd.io/etcd/client/v3"
	gresolver "google.golang.org/grpc/resolver"
)

type ETCDRegistry struct {
	client  *clientv3.Client
	service string

	commonOption

	release func(ctx context.Context) error
}

type ETCDOption interface {
	applyETCDOption(*ETCDRegistry)
}

func NewETCDRegistry(client *clientv3.Client, service string, options ...ETCDOption) *ETCDRegistry {
	r := &ETCDRegistry{client: client, service: service}
	r.init()
	for _, option := range options {
		option.applyETCDOption(r)
	}
	return r
}

func (e *ETCDRegistry) Register(ctx context.Context, endpoint string) (int, error) {
	lease, err := e.client.Grant(ctx, 15)
	if err != nil {
		return -1, err
	}
	e.release = func(ctx context.Context) (err error) {
		_, err = e.client.Revoke(ctx, lease.ID)
		return err
	}

	_, err = e.client.KeepAlive(ctx, lease.ID)
	if err != nil {
		return -1, err
	}
	for i := 0; i < e.maxID; i++ {
		key := fmt.Sprintf("%s/%s/workers/%d", e.prefix, e.service, i)
		txn := e.client.Txn(ctx).
			If(clientv3.Compare(clientv3.CreateRevision(key), "=", 0)).
			Then(clientv3.OpPut(key, endpoint, clientv3.WithLease(lease.ID)))
		resp, err := txn.Commit()
		if err != nil {
			return -1, err
		}
		if resp.Succeeded {
			return i, nil
		}
	}
	return -1, fmt.Errorf("no available workerId (0-%d) for service %s", e.maxID, e.service)
}

func (e *ETCDRegistry) Release(ctx context.Context, _ int) error {
	return e.release(ctx)
}

func NewETCDBuilder(client *clientv3.Client) gresolver.Builder {
	return &builder{c: client}
}

type builder struct {
	prefix string
	c      *clientv3.Client
}

func (b builder) Scheme() string {
	return "etcd"
}

func (b builder) Build(target gresolver.Target, cc gresolver.ClientConn, _ gresolver.BuildOptions) (gresolver.Resolver, error) {
	// Refer to https://github.com/grpc/grpc-go/blob/16d3df80f029f57cff5458f1d6da6aedbc23545d/clientconn.go#L1587-L1611
	endpoint := target.URL.Path
	if endpoint == "" {
		endpoint = target.URL.Opaque
	}
	endpoint = strings.TrimPrefix(endpoint, "/")
	r := &resolver{
		c:      b.c,
		target: endpoint,
		cc:     cc,
		prefix: b.prefix,
	}
	ctx := context.Background()
	ctx, r.cancel = context.WithCancel(ctx)
	r.wg.Add(1)
	return r, r.resolve(ctx)
}

type resolver struct {
	c      *clientv3.Client
	prefix string
	cc     gresolver.ClientConn
	target string

	wg     sync.WaitGroup
	ups    sync.Map
	cancel context.CancelFunc
}

func (r *resolver) resolve(ctx context.Context) error {
	key := fmt.Sprintf("%s/%s/workers", r.prefix, r.target)
	rsp, err := r.c.Get(ctx, key, clientv3.WithPrefix(), clientv3.WithSerializable())
	if err != nil {
		return err
	}

	for _, kv := range rsp.Kvs {
		addr := string(kv.Value)
		r.ups.Store(addr, struct{}{})
	}

	if err = r.update(); err != nil { // 更新 grpc conn 状态
		return err
	}

	go r.watch(ctx, key, rsp.Header.GetRevision()+1)
	return nil
}

func (r *resolver) watch(ctx context.Context, key string, revision int64) {
	defer r.wg.Done()
	wch := r.c.Watch(ctx, key, clientv3.WithPrefix(), clientv3.WithRev(revision))

	for {
		select {
		case <-ctx.Done():
			return
		case wresp, ok := <-wch:
			if !ok {
				// lg.Warn("watch closed", zap.String("target", r.target))
				return
			}
			if wresp.Err() != nil {
				// lg.Warn("watch failed", zap.String("target", r.target), zap.Error(wresp.Err()))
				return
			}
			for _, e := range wresp.Events {
				switch e.Type {
				case clientv3.EventTypePut:
					r.ups.Store(string(e.Kv.Value), struct{}{})
				case clientv3.EventTypeDelete:
					r.ups.Delete(string(e.Kv.Value))
				default:
					continue
				}
			}
			if err := r.update(); err != nil { // 更新 grpc conn 状态
				// lg.Error("update grpc conn state failed", zap.Error(err))
			}
		}
	}
}

func (r *resolver) update() error {
	var addrs []gresolver.Address
	r.ups.Range(func(key, value any) bool {
		k, _ := key.(string)
		addrs = append(addrs, gresolver.Address{Addr: k})
		return true
	})
	return r.cc.UpdateState(gresolver.State{Addresses: addrs})
}

// ResolveNow is a no-op here.
// It's just a hint, resolver can ignore this if it's not necessary.
func (r *resolver) ResolveNow(gresolver.ResolveNowOptions) {}

func (r *resolver) Close() {
	r.cancel()
	r.wg.Wait()
}

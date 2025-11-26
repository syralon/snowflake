package registry

type commonOption struct {
	ttl    int // seconds
	maxID  int
	prefix string
}

func (c *commonOption) init() {
	c.ttl = 15
	c.maxID = 1024
}

type OptionFunc func(*commonOption)

func (fn OptionFunc) applyETCDOption(registry *ETCDRegistry) {
	fn(&registry.commonOption)
}

func (fn OptionFunc) applyRedisOption(registry *RedisRegistry) {
	fn(&registry.commonOption)
}

func WithMaxID(id int) OptionFunc {
	return func(r *commonOption) {
		r.maxID = id
	}
}

func WitTTL(ttl int) OptionFunc {
	return func(r *commonOption) {
		r.ttl = ttl
	}
}

func WithPrefix(prefix string) OptionFunc {
	return func(r *commonOption) {
		r.prefix = prefix
	}
}

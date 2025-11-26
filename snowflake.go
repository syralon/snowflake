package snowflake

import (
	"fmt"
	"sync"
	"time"
)

const (
	// DefaultEpoch 2025-01-01 00:00:00+08:00
	DefaultEpoch = 1735660800000
	// about 69 years
	maxTimestampInt = 1<<41 - 1
	// about 139 years
	maxTimestampUint = 1<<42 - 1

	defaultNodeBits = 10
	defaultStepBits = 12

	maxBits = defaultNodeBits + defaultStepBits
)

type Option func(*Generator)

func WithEpoch(epoch time.Time) Option {
	return func(g *Generator) {
		g.epoch = epoch
	}
}

func WithEpochMilli(epochMilli int64) Option {
	return func(g *Generator) {
		g.epoch = time.UnixMilli(epochMilli)
	}
}

func WithNodeBits(bits uint8) Option {
	return func(g *Generator) {
		g.nodeBits = bits
	}
}

func WithStepBits(bits uint8) Option {
	return func(g *Generator) {
		g.stepBits = bits
	}
}

type Generator struct {
	lock sync.Mutex

	epoch time.Time
	node  int64
	// NodeBits holds the number of bits to use for Node
	// Remember, you have a total 22 bits to share between Node/Step
	nodeBits uint8
	// StepBits holds the number of bits to use for Step
	// Remember, you have a total 22 bits to share between Node/Step
	stepBits uint8

	nodeMax   int64
	stepMask  int64
	timeShift uint8
	nodeShift uint8

	step      int64
	timestamp int64
}

func New(node int, options ...Option) (*Generator, error) {
	g := &Generator{
		node:     int64(node),
		epoch:    time.UnixMilli(DefaultEpoch),
		nodeBits: defaultNodeBits,
		stepBits: defaultStepBits,
	}
	for _, opt := range options {
		opt(g)
	}
	if g.nodeBits == 0 || g.stepBits == 0 || g.nodeBits+g.stepBits > maxBits {
		return nil, ErrNodeBitsInvalid
	}
	g.nodeMax = -1 ^ (-1 << g.nodeBits)
	g.stepMask = -1 ^ (-1 << g.stepBits)
	g.timeShift = g.nodeBits + g.stepBits
	g.nodeShift = g.stepBits
	if g.node < 0 || g.node > g.nodeMax {
		return nil, fmt.Errorf("%w, it must between 0 and %d", ErrNodeNumberInvalid, g.nodeMax)
	}
	return g, nil
}

func MustNew(node int, options ...Option) *Generator {
	g, err := New(node, options...)
	if err != nil {
		panic(err)
	}
	return g
}

func (g *Generator) Next() int64 {
	now := time.Since(g.epoch).Milliseconds()
	if now > maxTimestampInt {
		panic("timestamp out of range, please make sure you have set a right epoch")
	}

	g.lock.Lock()
	defer g.lock.Unlock()

	if now == g.timestamp {
		g.step = (g.step + 1) & g.stepMask

		if g.step == 0 {
			for now <= g.timestamp {
				now = time.Since(g.epoch).Milliseconds()
			}
		}
	} else {
		g.step = 0
	}

	g.timestamp = now

	return (now)<<g.timeShift |
		(g.node << g.nodeShift) |
		(g.step)
}

func (g *Generator) NextUint() uint64 {
	now := time.Since(g.epoch).Milliseconds()
	if now > maxTimestampUint {
		panic("timestamp out of range, please make sure you have set a right epoch")
	}
	g.lock.Lock()
	defer g.lock.Unlock()

	if now == g.timestamp {
		g.step = (g.step + 1) & g.stepMask

		if g.step == 0 {
			for now <= g.timestamp {
				now = time.Since(g.epoch).Milliseconds()
			}
		}
	} else {
		g.step = 0
	}

	g.timestamp = now

	return uint64(now)<<g.timeShift |
		uint64(g.node)<<g.nodeShift |
		uint64(g.step)
}

func (g *Generator) Time(id int64) time.Time {
	return time.UnixMilli(id>>g.timeShift + g.epoch.UnixMilli())
}

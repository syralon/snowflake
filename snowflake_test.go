package snowflake

import (
	"testing"
)

func TestSnowflake(t *testing.T) {
	t.Log(MustNew(1).Next())
	t.Log(MustNew(1).Next())
	t.Log(MustNew(2).Next())
	t.Log(MustNew(2).Next())
}

// lazy check if Generate will create duplicate IDs
// would be good to later enhance this with more smarts
func TestGenerateDuplicateID(t *testing.T) {
	node, _ := New(1)

	var x, y int64
	for i := 0; i < 1000000; i++ {
		y = node.Next()
		if x == y {
			t.Errorf("x(%d) & y(%d) are the same", x, y)
		}
		x = y
	}
}

func BenchmarkGenerate(b *testing.B) {
	node, _ := New(1)

	b.ReportAllocs()

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		_ = node.Next()
	}
}

func BenchmarkGenerateUint(b *testing.B) {
	node, _ := New(1)

	b.ReportAllocs()

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		_ = node.NextUint()
	}
}

func BenchmarkGenerateMaxSequence(b *testing.B) {
	node, _ := New(1, WithNodeBits(1), WithStepBits(21))

	b.ReportAllocs()

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		_ = node.Next()
	}
}

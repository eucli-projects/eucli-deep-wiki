// Package propertytest 为命令行属性测试提供固定种子的确定性随机源。
//
// 常规回归始终使用固定种子，保证失败可精确复现；需要放开探索时用
// EUCLI_DW_PROPERTY_SEED 覆写。本包只被 *_test.go 引用，不进入生产路径。
//
// 它与服务端同名包各自独立：两侧只共享契约，不共享代码。
package propertytest

import (
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// DefaultSeed 是常规回归使用的固定随机种子。
const DefaultSeed uint64 = 20261211

// Seed 读取属性测试种子：默认固定，可用 EUCLI_DW_PROPERTY_SEED 覆写。
func Seed(tb testing.TB) uint64 {
	tb.Helper()

	raw := strings.TrimSpace(os.Getenv("EUCLI_DW_PROPERTY_SEED"))
	if raw == "" {
		return DefaultSeed
	}
	seed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		tb.Fatalf("EUCLI_DW_PROPERTY_SEED=%q 不是合法的无符号整数: %v", raw, err)
	}
	return seed
}

// Rand 返回以种子初始化的确定性随机源。
func Rand(tb testing.TB) *rand.Rand {
	tb.Helper()

	seed := Seed(tb)
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

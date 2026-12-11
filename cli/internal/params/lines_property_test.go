package params

import (
	"math"
	"math/rand/v2"
	"testing"

	"eucli-dw/internal/propertytest"
)

// TestPropertyLineRangeStringParseRoundTrip 覆盖随机合法行区间的写法往返：
// 归一后的写法再解析必须回到同一区间，前后空白不影响解释。
func TestPropertyLineRangeStringParseRoundTrip(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 300 {
		span := propertyLineRange(rnd)
		encoded := span.String()

		parsed, err := ParseLineRange(encoded)
		if err != nil {
			t.Fatalf("ParseLineRange(%q) error = %v", encoded, err)
		}
		if parsed != span {
			t.Fatalf("ParseLineRange(%q) = %#v, want %#v", encoded, parsed, span)
		}

		spaced, err := ParseLineRange("  " + encoded + "  ")
		if err != nil {
			t.Fatalf("ParseLineRange(带空白 %q) error = %v", encoded, err)
		}
		if spaced != span {
			t.Fatalf("带空白解析 = %#v, want %#v", spaced, span)
		}
	}
}

// TestPropertyLineRangeBoundaryRoundTrip 守住极端取值：最大整数行号与
// 开放区间也必须能稳定地写出再读回。
func TestPropertyLineRangeBoundaryRoundTrip(t *testing.T) {
	t.Parallel()

	spans := []LineRange{
		{},
		{Start: 1, End: 1},
		{Start: math.MaxInt, End: math.MaxInt},
		{Start: 1, End: math.MaxInt},
		{Start: math.MaxInt},
		{End: math.MaxInt},
	}
	for _, span := range spans {
		encoded := span.String()
		parsed, err := ParseLineRange(encoded)
		if err != nil {
			t.Fatalf("ParseLineRange(%q) error = %v", encoded, err)
		}
		if parsed != span {
			t.Fatalf("ParseLineRange(%q) = %#v, want %#v", encoded, parsed, span)
		}
	}
}

// TestPropertyNormalizeFindLimit 覆盖任意输入下的条数收敛：结果永远落在
// 默认值与硬上限之间，区间内的值原样保留。
func TestPropertyNormalizeFindLimit(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 300 {
		limit := rnd.IntN(40001) - 20000
		got := NormalizeFindLimit(limit)

		switch {
		case limit <= 0:
			if got != DefaultFindLimit {
				t.Fatalf("NormalizeFindLimit(%d) = %d, want %d", limit, got, DefaultFindLimit)
			}
		case limit > MaxFindLimit:
			if got != MaxFindLimit {
				t.Fatalf("NormalizeFindLimit(%d) = %d, want %d", limit, got, MaxFindLimit)
			}
		default:
			if got != limit {
				t.Fatalf("NormalizeFindLimit(%d) = %d, want 原值", limit, got)
			}
		}
	}
}

func propertyLineRange(rnd *rand.Rand) LineRange {
	limit := 1 + rnd.IntN(1_000_000)
	switch rnd.IntN(5) {
	case 0:
		return LineRange{}
	case 1:
		return LineRange{Start: limit, End: limit}
	case 2:
		return LineRange{Start: limit}
	case 3:
		return LineRange{End: limit}
	default:
		start := 1 + rnd.IntN(limit)
		return LineRange{Start: start, End: start + rnd.IntN(limit-start+1)}
	}
}

package params

import (
	"errors"
	"strings"
	"testing"
)

// FuzzParseLineRange 用任意行区间写法驱动解析：绝不 panic；错误一律收敛为
// ErrInvalidLineRange，成功结果必须能原样写出并再次解析回同一区间。
func FuzzParseLineRange(f *testing.F) {
	for _, seed := range []string{
		"", "  ", "1", "1-2", "2-1", "0", "-1", "1-", "-2", "abc", "1-2-3",
		"中文", "-", "18446744073709551616", "1\x002", " 3 - 8 ", "01", "1-01",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		span, err := ParseLineRange(raw)
		if err != nil {
			if !errors.Is(err, ErrInvalidLineRange) {
				t.Fatalf("ParseLineRange(%q) error = %v, want ErrInvalidLineRange", raw, err)
			}
			return
		}

		propertyAssertLineRange(t, raw, span)

		encoded := span.String()
		again, err := ParseLineRange(encoded)
		if err != nil {
			t.Fatalf("ParseLineRange(%q) error = %v", encoded, err)
		}
		if again != span {
			t.Fatalf("往返 %q -> %q 得到 %#v, want %#v", raw, encoded, again, span)
		}
	})
}

func propertyAssertLineRange(t *testing.T, raw string, span LineRange) {
	t.Helper()

	if span.Start < 0 || span.End < 0 {
		t.Fatalf("ParseLineRange(%q) = %#v, 行号不能为负", raw, span)
	}
	if span.Start > 0 && span.End > 0 && span.Start > span.End {
		t.Fatalf("ParseLineRange(%q) = %#v, 起始行大于结束行", raw, span)
	}
	if span.IsZero() && strings.TrimSpace(raw) != "" {
		t.Fatalf("ParseLineRange(%q) = 零值, want 错误", raw)
	}
}

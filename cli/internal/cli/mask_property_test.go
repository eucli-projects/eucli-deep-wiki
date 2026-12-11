package cli

import (
	"bytes"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"eucli-dw/internal/propertytest"
	"eucli-dw/internal/settings"
)

// TestPropertyMaskKeyKeepsRunes 守住脱敏输出：任意钥匙（含中文等多字节字符）
// 打码后必须仍是合法 UTF-8，首尾各保留四个字符，中间整段隐藏。
func TestPropertyMaskKeyKeepsRunes(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 300 {
		key := propertyMaskKey(rnd)
		masked := maskKey(key)

		switch {
		case key == "":
			if masked != "（未设置）" {
				t.Fatalf("maskKey(\"\") = %q", masked)
			}
		case utf8.RuneCountInString(key) <= 8:
			if masked != "****" {
				t.Fatalf("短钥匙 %q 的掩码 = %q, want ****", key, masked)
			}
		default:
			runes := []rune(key)
			want := string(runes[:4]) + "****" + string(runes[len(runes)-4:])
			if masked != want {
				t.Fatalf("maskKey(%q) = %q, want %q", key, masked, want)
			}
			if !utf8.ValidString(masked) {
				t.Fatalf("maskKey(%q) 输出了非法 UTF-8: %q", key, masked)
			}
		}
	}
}

// TestPropertyConfigShowHidesKey 守住端到端脱敏：配置展示输出里绝不能出现
// 完整钥匙，多字节钥匙同样如此。
func TestPropertyConfigShowHidesKey(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 20 {
		key := propertyMaskKey(rnd)
		if utf8.RuneCountInString(key) <= 8 {
			continue
		}

		path := filepath.Join(t.TempDir(), "config.json")
		original := &settings.Settings{Server: "http://127.0.0.1:9997", APIKey: key}
		if err := original.Save(path); err != nil {
			t.Fatalf("Save() error = %v", err)
		}

		stdout := &bytes.Buffer{}
		stderr := &bytes.Buffer{}
		if code := Run([]string{"config", "show", "--config", path}, stdout, stderr); code != exitOK {
			t.Fatalf("config show code = %d, stderr = %q", code, stderr.String())
		}
		if strings.Contains(stdout.String(), key) {
			t.Fatalf("config show 输出了完整钥匙: %q", stdout.String())
		}
	}
}

func propertyMaskKey(rnd *rand.Rand) string {
	const alphabet = "abcXYZ0123中文密钥密码钥匙-_.~"
	length := rnd.IntN(25)
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	return string(runes)
}

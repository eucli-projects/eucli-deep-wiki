package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"eucli-dw/internal/propertytest"
)

// TestPropertySegmentsPreserveCommandLineOrder 用随机段数与随机失败组合驱动
// 多段编排：结果必须按命令行顺序落位，输出稳定可复现，失败不吞掉成功段。
func TestPropertySegmentsPreserveCommandLineOrder(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for iteration := range 60 {
		count := rnd.IntN(7)
		labels := make([]string, count)
		failed := make(map[string]bool, count)
		for index := range labels {
			if index == 0 && rnd.IntN(3) == 0 {
				labels[index] = ""
			} else {
				labels[index] = fmt.Sprintf("段-%d-%d", iteration, index)
			}
			if rnd.IntN(4) == 0 {
				failed[labels[index]] = true
			}
		}

		batch := fetchSegments(labels, func(label string) (string, error) {
			if failed[label] {
				return "", fmt.Errorf("失败-%s", label)
			}
			return "值-" + label, nil
		})

		firstFailure := -1
		for index, label := range labels {
			if failed[label] {
				if batch.outcomes[index].err == nil {
					t.Fatalf("段 %q 失败没有被记录下来", label)
				}
				if firstFailure < 0 {
					firstFailure = index
				}
				continue
			}
			if batch.outcomes[index].err != nil {
				t.Fatalf("段 %q 成功却被记为失败: %v", label, batch.outcomes[index].err)
			}
			if want := "值-" + label; batch.outcomes[index].value != want {
				t.Fatalf("段 %q 结果 = %q, want %q", label, batch.outcomes[index].value, want)
			}
		}
		if firstFailure < 0 {
			if err := batch.firstError(); err != nil {
				t.Fatalf("全部成功却返回错误: %v", err)
			}
		} else if batch.firstError() == nil {
			t.Fatalf("存在失败段却返回 nil 错误")
		}

		wantCode := exitOK
		if firstFailure >= 0 {
			wantCode = exitFailure
		}

		var stdout, stderr bytes.Buffer
		code := renderSegments(&stdout, &stderr, batch, propertyRenderSegment)
		if code != wantCode {
			t.Fatalf("renderSegments() = %d, want %d", code, wantCode)
		}

		var againOut, againErr bytes.Buffer
		again := renderSegments(&againOut, &againErr, batch, propertyRenderSegment)
		if again != code || againOut.String() != stdout.String() || againErr.String() != stderr.String() {
			t.Fatalf("两次渲染结果不一致")
		}

		if count > 1 {
			last := -1
			for _, label := range labels {
				if failed[label] {
					continue
				}
				name := label
				if name == "" {
					name = "仓库根"
				}
				position := strings.Index(stdout.String(), "==> "+name+" <==")
				if position < 0 || position <= last {
					t.Fatalf("输出没有按命令行顺序给出段 %q: %q", name, stdout.String())
				}
				last = position
			}
		}

		var jsonOut, jsonErr bytes.Buffer
		jsonCode := writeSegmentsJSON(&jsonOut, &jsonErr, "items", batch)
		if jsonCode != wantCode {
			t.Fatalf("writeSegmentsJSON() = %d, want %d", jsonCode, wantCode)
		}
		if jsonOut.Len() > 0 && !json.Valid(jsonOut.Bytes()) {
			t.Fatalf("writeSegmentsJSON() 输出不是合法 JSON: %q", jsonOut.String())
		}
	}
}

func propertyRenderSegment(out io.Writer, _ string, value string, _ bool) {
	_, _ = io.WriteString(out, value+"\n")
}

package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVersionUsesInjectedBuildVersion(t *testing.T) {
	prev := buildVersion
	buildVersion = "0.1.3"
	t.Cleanup(func() { buildVersion = prev })

	var stdout, stderr bytes.Buffer
	code := runVersion(nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runVersion() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "eucli-dw 0.1.3") {
		t.Fatalf("stdout = %q, want to contain %q", stdout.String(), "eucli-dw 0.1.3")
	}
}

package gitserve

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssueCertificate(t *testing.T) {
	certificate, caPEM, err := IssueCertificate()
	if err != nil {
		t.Fatalf("IssueCertificate() error = %v", err)
	}
	if len(caPEM) == 0 {
		t.Fatal("CA 证书为空")
	}
	block, _ := pem.Decode(caPEM)
	if block == nil {
		t.Fatal("CA 证书不是合法 PEM")
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("解析 CA 证书失败：%v", err)
	}
	if !ca.IsCA {
		t.Fatal("CA 证书缺少 IsCA")
	}

	if len(certificate.Certificate) != 1 {
		t.Fatalf("服务证书链长度 = %d", len(certificate.Certificate))
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatalf("解析服务证书失败：%v", err)
	}
	if err := leaf.VerifyHostname("127.0.0.1"); err != nil {
		t.Fatalf("服务证书不匹配 127.0.0.1：%v", err)
	}
	if err := leaf.CheckSignatureFrom(ca); err != nil {
		t.Fatalf("服务证书并非由 CA 签发：%v", err)
	}
}

func TestStartWritesCAAndServesURL(t *testing.T) {
	projectRoot := t.TempDir()
	bareRoot := filepath.Join(projectRoot, "repos")
	if err := os.MkdirAll(bareRoot, 0o755); err != nil {
		t.Fatalf("创建裸仓库根目录失败：%v", err)
	}

	server, err := Start(projectRoot, bareRoot)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = server.Close()
		}
	})

	if filepath.Dir(server.CAFilePath()) != projectRoot {
		t.Fatalf("CA 路径 = %q，期望落在 %q 下", server.CAFilePath(), projectRoot)
	}
	if _, err := os.Stat(server.CAFilePath()); err != nil {
		t.Fatalf("CA 证书没有落盘：%v", err)
	}
	url := server.URL("demo")
	if !strings.HasPrefix(url, "https://127.0.0.1:") || !strings.HasSuffix(url, "/demo.git") {
		t.Fatalf("URL() = %q", url)
	}

	if err := server.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	closed = true
	if err := server.Close(); err != nil {
		t.Fatalf("重复 Close() error = %v", err)
	}
}

func TestStartRejectsMissingBareRoot(t *testing.T) {
	if _, err := Start(t.TempDir(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("Start() error = nil，期望缺少目录错误")
	}
}

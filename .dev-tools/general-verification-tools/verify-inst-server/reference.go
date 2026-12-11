package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"devtools/common/instclient"
)

// 参考仓库的固定事实：内容里带一个独一无二的关键字，供检索与读取断言。
const (
	referenceRepositoryName = "reference"
	referenceBranch         = "main"
	referenceNeedle         = "verify-inst-needle"
	referenceReadmePath     = "README.md"
	referenceGuidePath      = "docs/guide.md"
	referenceSourcePath     = "src/main.go"
)

const (
	referenceReadme = "# eucli-deep-wiki 验证参考仓库\n" +
		"\n" +
		"本仓库由 verify-inst-server 在隔离临时目录生成，不依赖外网仓库服务。\n" +
		"\n" +
		referenceNeedle + " 出现在这里，供内容检索与文件读取验证使用。\n"
	referenceGuide = "# 验证指南\n" +
		"\n" +
		"目录树、文件读取与内容检索都经由同一条本地 HTTPS 链路。\n"
	referenceSource = "package main\n\nfunc main() {}\n"
)

// referenceRepository 是一份本地只读参考仓库与它的 HTTPS smart HTTP 服务。
type referenceRepository struct {
	// URL 是命令行注册仓库时使用的地址。
	URL string
	// CAPath 是签发本地服务证书的 CA 文件，供服务端子进程校验。
	CAPath string

	server *http.Server
}

// startReferenceRepository 铺一份真实 Git 仓库，并在本机回环上以自签名 TLS 提供只读访问。
func startReferenceRepository(ctx context.Context, workspace *instclient.Workspace) (*referenceRepository, error) {
	projectRoot := workspace.Path("git")
	sourceDir := filepath.Join(projectRoot, "source")
	if err := writeReferenceFiles(sourceDir); err != nil {
		return nil, err
	}
	if err := createGitRepository(ctx, sourceDir); err != nil {
		return nil, err
	}

	bareParent := filepath.Join(projectRoot, "repos")
	if err := os.MkdirAll(bareParent, 0o755); err != nil {
		return nil, fmt.Errorf("创建裸仓库目录失败：%w", err)
	}
	bareDir := filepath.Join(bareParent, referenceRepositoryName+".git")
	if err := runGit(ctx, "", "clone", "-q", "--bare", sourceDir, bareDir); err != nil {
		return nil, fmt.Errorf("制作裸仓库失败：%w", err)
	}
	if err := runGit(ctx, bareDir, "update-server-info"); err != nil {
		return nil, fmt.Errorf("刷新仓库静态索引失败：%w", err)
	}

	issued, err := issueLocalCertificate()
	if err != nil {
		return nil, err
	}
	caPath := filepath.Join(projectRoot, "git-ca.pem")
	if err := os.WriteFile(caPath, issued.caPEM, 0o644); err != nil {
		return nil, fmt.Errorf("写入 CA 证书失败：%w", err)
	}

	gitBinary, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("未找到 git：%w", err)
	}
	handler := &cgi.Handler{
		Path: gitBinary,
		Args: []string{"http-backend"},
		Env: []string{
			"GIT_PROJECT_ROOT=" + bareParent,
			"GIT_HTTP_EXPORT_ALL=1",
		},
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("监听参考仓库端口失败：%w", err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return nil, errors.New("参考仓库监听地址类型不受支持")
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{issued.certificate},
		MinVersion:   tls.VersionTLS12,
	}
	server := &http.Server{
		Handler:           handler,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		serveErr := server.Serve(tls.NewListener(listener, tlsConfig))
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			_, _ = fmt.Fprintf(os.Stderr, "参考仓库 HTTPS 服务退出：%v\n", serveErr)
		}
	}()

	return &referenceRepository{
		URL:    fmt.Sprintf("https://127.0.0.1:%d/%s.git", address.Port, referenceRepositoryName),
		CAPath: caPath,
		server: server,
	}, nil
}

// Close 关闭参考仓库服务。
func (repository *referenceRepository) Close() error {
	if repository == nil || repository.server == nil {
		return nil
	}
	err := repository.server.Close()
	repository.server = nil
	return err
}

// writeReferenceFiles 铺出含多个目录与文件的参考仓库工作树。
func writeReferenceFiles(sourceDir string) error {
	files := map[string]string{
		referenceReadmePath: referenceReadme,
		referenceGuidePath:  referenceGuide,
		referenceSourcePath: referenceSource,
	}
	for relative, content := range files {
		path := filepath.Join(sourceDir, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("创建参考仓库目录失败：%w", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入参考仓库文件 %s 失败：%w", relative, err)
		}
	}
	return nil
}

// createGitRepository 把参考仓库工作树提交成一个 main 分支仓库。
func createGitRepository(ctx context.Context, sourceDir string) error {
	if err := runGit(ctx, "", "init", "-q", "-b", referenceBranch, sourceDir); err != nil {
		return fmt.Errorf("初始化参考仓库失败：%w", err)
	}
	if err := runGit(ctx, sourceDir, "add", "-A"); err != nil {
		return fmt.Errorf("暂存参考仓库文件失败：%w", err)
	}
	if err := runGit(ctx, sourceDir, "commit", "-q", "-m", "verify-inst-server reference"); err != nil {
		return fmt.Errorf("提交参考仓库失败：%w", err)
	}
	return nil
}

// runGit 跑一条真实 git 命令；身份与交互开关全部显式给出，不读取用户配置。
func runGit(ctx context.Context, dir string, args ...string) error {
	command := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		command.Dir = dir
	}
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=verify-inst-server",
		"GIT_AUTHOR_EMAIL=verify-inst-server@example.invalid",
		"GIT_COMMITTER_NAME=verify-inst-server",
		"GIT_COMMITTER_EMAIL=verify-inst-server@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

// issuedCertificate 是本地服务证书与对应的 CA 证书 PEM。
type issuedCertificate struct {
	certificate tls.Certificate
	caPEM       []byte
}

// issueLocalCertificate 生成只用于本次验证的 CA 与 127.0.0.1 服务证书。
func issueLocalCertificate() (issuedCertificate, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return issuedCertificate{}, fmt.Errorf("生成 CA 私钥失败：%w", err)
	}
	now := time.Now()
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "eucli-inst verification CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return issuedCertificate{}, fmt.Errorf("签发 CA 证书失败：%w", err)
	}
	caCertificate, err := x509.ParseCertificate(caDER)
	if err != nil {
		return issuedCertificate{}, fmt.Errorf("解析 CA 证书失败：%w", err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return issuedCertificate{}, fmt.Errorf("生成服务私钥失败：%w", err)
	}
	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, caCertificate, &leafKey.PublicKey, caKey)
	if err != nil {
		return issuedCertificate{}, fmt.Errorf("签发服务证书失败：%w", err)
	}

	return issuedCertificate{
		certificate: tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey},
		caPEM:       pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
	}, nil
}

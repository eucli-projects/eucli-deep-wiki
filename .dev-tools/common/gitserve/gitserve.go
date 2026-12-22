// Package gitserve 在本机回环地址上以自签名 TLS 提供只读 Git smart HTTP 服务。
//
// 调用方把裸仓库放在 bareRoot 下（形如 <name>.git），即可用 URL(name) 作为
// 远端地址；CA 证书写到 projectRoot/git-ca.pem，供服务端子进程校验。服务只绑定
// 127.0.0.1 的随机端口，不触碰宿主机既有服务与固定端口。
package gitserve

import (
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
	"time"
)

const (
	// caFileName 是签发本地服务证书的 CA 文件名，固定落在 projectRoot 下。
	caFileName = "git-ca.pem"
	// requestTimeout 防止参考仓库请求长期占用连接。
	requestTimeout = 10 * time.Second
)

// Server 是一份正在运行的只读 smart HTTP 服务。
type Server struct {
	caPath  string
	baseURL string
	server  *http.Server
}

// Start 在 bareRoot 上提供只读访问，并把 CA 证书写到 projectRoot/git-ca.pem。
//
// bareRoot 必须已经存在；仓库名与远端地址由调用方自己决定，本函数只负责
// 把目录里的裸仓库原样暴露出去，不做任何写操作。
func Start(projectRoot string, bareRoot string) (*Server, error) {
	absProject, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, fmt.Errorf("解析服务根目录失败：%w", err)
	}
	absBare, err := filepath.Abs(bareRoot)
	if err != nil {
		return nil, fmt.Errorf("解析裸仓库根目录失败：%w", err)
	}
	info, err := os.Stat(absBare)
	if err != nil {
		return nil, fmt.Errorf("裸仓库根目录 %s 不可用：%w", absBare, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("裸仓库根目录 %s 必须是目录", absBare)
	}

	certificate, caPEM, err := IssueCertificate()
	if err != nil {
		return nil, err
	}
	caPath := filepath.Join(absProject, caFileName)
	if err := os.WriteFile(caPath, caPEM, 0o644); err != nil {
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
			"GIT_PROJECT_ROOT=" + absBare,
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
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	}
	server := &http.Server{
		Handler:           handler,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: requestTimeout,
	}
	go func() {
		serveErr := server.Serve(tls.NewListener(listener, tlsConfig))
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			_, _ = fmt.Fprintf(os.Stderr, "参考仓库 HTTPS 服务退出：%v\n", serveErr)
		}
	}()

	return &Server{
		caPath:  caPath,
		baseURL: fmt.Sprintf("https://127.0.0.1:%d", address.Port),
		server:  server,
	}, nil
}

// CAFilePath 返回供服务端子进程校验的 CA 证书路径。
func (s *Server) CAFilePath() string {
	return s.caPath
}

// URL 返回某个裸仓库的访问地址。
func (s *Server) URL(name string) string {
	return s.baseURL + "/" + name + ".git"
}

// Close 关闭服务；重复调用是幂等的。
func (s *Server) Close() error {
	if s == nil || s.server == nil {
		return nil
	}
	err := s.server.Close()
	s.server = nil
	return err
}

// IssueCertificate 生成只用于本次验证的 CA 与 127.0.0.1 服务证书。
func IssueCertificate() (tls.Certificate, []byte, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("生成 CA 私钥失败：%w", err)
	}
	now := time.Now()
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "eucli-deep-wiki verification CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("签发 CA 证书失败：%w", err)
	}
	caCertificate, err := x509.ParseCertificate(caDER)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("解析 CA 证书失败：%w", err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("生成服务私钥失败：%w", err)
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
		return tls.Certificate{}, nil, fmt.Errorf("签发服务证书失败：%w", err)
	}

	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	return tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}, caPEM, nil
}

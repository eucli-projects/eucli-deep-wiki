package generator

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// deriveAPIKey 由随机种子派生出 64 位小写十六进制钥匙。
//
// 这是「受控随机」：钥匙本身有足够熵，但同一颗种子永远得到同一把钥匙，
// 生成器源码里不出现任何凭据字面量。
func deriveAPIKey(seed int64) string {
	return deriveContent(seed, "service-profile", "api-key")
}

// deriveContent 由种子与内容标签派生一段稳定的十六进制文本。
func deriveContent(seed int64, labels ...string) string {
	digest := deriveDigest(seed, labels...)
	return hex.EncodeToString(digest[:])
}

// deriveDigest 把种子与标签串接后做 SHA-256。
func deriveDigest(seed int64, labels ...string) [sha256.Size]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("eucli-testdata"))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(strconv.FormatInt(seed, 10)))
	for _, label := range labels {
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(label))
	}
	var digest [sha256.Size]byte
	copy(digest[:], hasher.Sum(nil))
	return digest
}

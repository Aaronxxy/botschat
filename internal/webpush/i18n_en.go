package webpush

import "pichat/internal/i18n"

// English versions of webpush errors shown to people, keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		"p256dh 不是 65 字节的 P-256 公钥": "p256dh is not a 65-byte P-256 public key",
		"p256dh 不是有效的 P-256 公钥":     "p256dh is not a valid P-256 public key",
		"auth 不是 16 字节":             "auth is not 16 bytes",
		"payload 太大（%d 字节，最多 %d）":   "payload too large (%d bytes, at most %d)",
		"auth 无效":      "auth is invalid",
		"VAPID 私钥无效":   "Invalid VAPID private key",
		"endpoint 无效":  "endpoint is invalid",
		"推送服务返回 %d：%s": "The push service returned %d: %s",
	})
}

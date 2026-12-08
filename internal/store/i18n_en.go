package store

import "pichat/internal/i18n"

// English versions of store errors shown to people, keyed by the Chinese format string.
func init() {
	i18n.Add(map[string]string{
		"%s 应该是 32 字节，实际 %d 字节": "%s should be 32 bytes, it is %d bytes",
		"密文格式不对":                "Invalid ciphertext format",
		"无法解密（secret.key 换过了？）": "Cannot decrypt (was secret.key replaced?)",
		"实例密钥不可用（secret.key）":   "The instance key is not available (secret.key)",
	})
}

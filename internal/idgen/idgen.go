// Package idgen 提供随机 ID / 密码生成工具。
package idgen

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
)

const passwordCharset = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// Hex 返回 n 字节随机数据的十六进制字符串（长度 2n）。
func Hex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("idgen: crypto/rand 不可用: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// ShortID 返回长度约 n 个字符的短 ID。
func ShortID(n int) string {
	if n <= 0 {
		n = 12
	}
	s := Hex((n + 1) / 2)
	return s[:n]
}

// Password 生成不含易混淆字符的随机密码。
func Password(n int) string {
	if n <= 0 {
		n = 16
	}
	max := big.NewInt(int64(len(passwordCharset)))
	out := make([]byte, 0, n)
	for len(out) < n {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("idgen: crypto/rand 不可用: " + err.Error())
		}
		out = append(out, passwordCharset[v.Int64()])
	}
	return string(out)
}

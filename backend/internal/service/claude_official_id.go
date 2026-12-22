package service

import (
	"crypto/rand"
	"math/big"
	"time"
)

// 官方风格 ID：前缀 + 24 位 base59。
//
//	value = ((unix_ns + offset) << 68) | random68
//
// 高位是纳秒时间戳，低 68 位是密码学随机数：
//   - 同一时刻生成的 ID 靠 68 位随机数区分，碰撞概率约 2^-68，无需查库去重；
//   - 字母表按 ASCII 升序排列且定宽补零，所以 ID 的字符串顺序 = 生成时间顺序。
const (
	// 去掉了易混淆的 I、O、l，共 59 个字符，按 ASCII 升序。
	claudeOfficialIDAlphabet = "0123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	claudeOfficialIDWidth    = 24
	claudeOfficialIDNsOffset = uint64(1346698295641089400)
	claudeOfficialIDRandBits = 68
)

var claudeOfficialIDBase = big.NewInt(int64(len(claudeOfficialIDAlphabet)))

// newClaudeOfficialID 生成 prefix + 24 位 base59 的官方风格 ID。
func newClaudeOfficialID(prefix string, unixNano int64) string {
	return prefix + encodeClaudeOfficialBase59(claudeOfficialIDValue(unixNano, claudeOfficialIDRandom68()))
}

// claudeOfficialIDValue 拼出 ((unix_ns + offset) << 68) | random68。
func claudeOfficialIDValue(unixNano int64, random68 *big.Int) *big.Int {
	v := new(big.Int).SetUint64(uint64(unixNano) + claudeOfficialIDNsOffset)
	v.Lsh(v, claudeOfficialIDRandBits)
	return v.Or(v, random68)
}

// claudeOfficialIDRandom68 返回 68 位密码学随机数。
// Go 1.24 起 crypto/rand.Read 不会返回错误（失败时直接终止进程），无需兜底分支。
func claudeOfficialIDRandom68() *big.Int {
	var buf [9]byte // 72 位，丢掉最高 4 位得到 68 位
	_, _ = rand.Read(buf[:])
	buf[0] &= 0x0F
	return new(big.Int).SetBytes(buf[:])
}

// encodeClaudeOfficialBase59 把数值编码成 base59，不足 24 位左侧补 '0'。
// 当前时间戳下数值约 130 位，远小于 24 位 base59 的容量（约 141 位），不会超宽。
func encodeClaudeOfficialBase59(v *big.Int) string {
	n := new(big.Int).Set(v)
	mod := new(big.Int)
	digits := make([]byte, 0, claudeOfficialIDWidth)
	for n.Sign() > 0 {
		n.DivMod(n, claudeOfficialIDBase, mod)
		digits = append(digits, claudeOfficialIDAlphabet[mod.Int64()])
	}
	for len(digits) < claudeOfficialIDWidth {
		digits = append(digits, claudeOfficialIDAlphabet[0])
	}
	// 低位在前，翻转成高位在前
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

// claudeOfficialIDNow 是生成时间的来源，测试可替换。
var claudeOfficialIDNow = time.Now

package service

import (
	"math/big"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// decodeClaudeOfficialIDTime 反解官方风格 ID 里的纳秒时间戳（仅测试用）。
func decodeClaudeOfficialIDTime(t *testing.T, id string) time.Time {
	t.Helper()
	idx := strings.IndexByte(id, '_')
	require.Greater(t, idx, 0, "id must have a prefix: %s", id)
	v := new(big.Int)
	for _, ch := range id[idx+1:] {
		pos := strings.IndexRune(claudeOfficialIDAlphabet, ch)
		require.GreaterOrEqual(t, pos, 0, "char %q not in alphabet", ch)
		v.Mul(v, claudeOfficialIDBase)
		v.Add(v, big.NewInt(int64(pos)))
	}
	v.Rsh(v, claudeOfficialIDRandBits)
	ns := v.Uint64() - claudeOfficialIDNsOffset
	return time.Unix(0, int64(ns))
}

func TestClaudeOfficialIDAlphabet(t *testing.T) {
	require.Len(t, claudeOfficialIDAlphabet, 59)
	require.NotContains(t, claudeOfficialIDAlphabet, "I")
	require.NotContains(t, claudeOfficialIDAlphabet, "O")
	require.NotContains(t, claudeOfficialIDAlphabet, "l")
	// 升序是"字符串顺序 = 时间顺序"的前提
	require.True(t, sort.SliceIsSorted([]byte(claudeOfficialIDAlphabet), func(i, j int) bool {
		return claudeOfficialIDAlphabet[i] < claudeOfficialIDAlphabet[j]
	}))
}

// 用真实的官方 message id 校验字母表和偏移量：反解出的时间必须落在合理区间。
func TestClaudeOfficialID_DecodesRealOfficialID(t *testing.T) {
	got := decodeClaudeOfficialIDTime(t, "msg_011CiGqoVrnsUZqzwdvocNPC")
	require.True(t, got.After(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)), "decoded %s", got)
	require.True(t, got.Before(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)), "decoded %s", got)
}

func TestGenerateClaudeRequestID_Format(t *testing.T) {
	id := GenerateClaudeRequestID()
	require.True(t, strings.HasPrefix(id, "req_"), id)
	require.Len(t, id, 4+claudeOfficialIDWidth)
	for _, ch := range id[4:] {
		require.True(t, strings.ContainsRune(claudeOfficialIDAlphabet, ch), "char %q", ch)
	}
	require.LessOrEqual(t, len(id), maxClaudeRequestIDLen)
}

func TestClaudeOfficialID_TimestampRoundTrip(t *testing.T) {
	ns := time.Date(2026, 12, 23, 10, 30, 0, 123456789, time.UTC).UnixNano()
	id := newClaudeOfficialID("req_", ns)
	require.Equal(t, ns, decodeClaudeOfficialIDTime(t, id).UnixNano())
}

func TestClaudeOfficialID_SortsByTime(t *testing.T) {
	base := time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC).UnixNano()
	earlier := newClaudeOfficialID("req_", base)
	later := newClaudeOfficialID("req_", base+1_000) // 晚 1 微秒
	require.Less(t, earlier, later)

	// 时间相近的 ID 共享前缀（第 6 位约每 256 秒进一位，取 5 位避免恰好跨进位时偶发失败）
	a := newClaudeOfficialID("req_", base)
	b := newClaudeOfficialID("req_", base+int64(500*time.Millisecond))
	require.Equal(t, a[:4+5], b[:4+5])
}

func TestClaudeOfficialID_UniqueAtSameInstant(t *testing.T) {
	ns := time.Now().UnixNano()
	seen := make(map[string]struct{}, 20000)
	for i := 0; i < 20000; i++ {
		id := newClaudeOfficialID("req_", ns)
		_, dup := seen[id]
		require.False(t, dup, "duplicate id %s", id)
		seen[id] = struct{}{}
	}
}

// 打印几个样例（go test -v -run Samples 可见），并检查它们按生成顺序递增。
func TestGenerateClaudeRequestID_Samples(t *testing.T) {
	prev := ""
	for i := 0; i < 5; i++ {
		id := GenerateClaudeRequestID()
		decoded := decodeClaudeOfficialIDTime(t, id)
		t.Logf("sample %d: %s  decoded=%s", i+1, id, decoded.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05.000000000"))
		require.Less(t, prev, id)
		prev = id
		time.Sleep(time.Millisecond)
	}
	official := "msg_011CiGqoVrnsUZqzwdvocNPC"
	t.Logf("real official %s  decoded=%s", official, decodeClaudeOfficialIDTime(t, official).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05.000000000"))
}

func TestEncodeClaudeOfficialBase59_PadsToWidth(t *testing.T) {
	require.Equal(t, strings.Repeat("0", claudeOfficialIDWidth), encodeClaudeOfficialBase59(big.NewInt(0)))
	require.Equal(t, strings.Repeat("0", claudeOfficialIDWidth-1)+"z", encodeClaudeOfficialBase59(big.NewInt(58)))
	require.Equal(t, strings.Repeat("0", claudeOfficialIDWidth-2)+"10", encodeClaudeOfficialBase59(big.NewInt(59)))
}

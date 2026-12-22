package service

import (
	"context"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestClaudeRequestIDEnabledForAPIKey(t *testing.T) {
	cfg := &config.Config{ClaudeRequestIDGroupIDs: []int64{12, 34}}
	gid := int64(12)
	anthropicKey := &APIKey{GroupID: &gid, Group: &Group{ID: 12, Platform: PlatformAnthropic}}

	require.True(t, ClaudeRequestIDEnabledForAPIKey(cfg, anthropicKey))

	// 名单外分组
	otherGID := int64(99)
	require.False(t, ClaudeRequestIDEnabledForAPIKey(cfg, &APIKey{GroupID: &otherGID, Group: &Group{ID: 99, Platform: PlatformAnthropic}}))
	// 名单内但不是 Claude 分组
	require.False(t, ClaudeRequestIDEnabledForAPIKey(cfg, &APIKey{GroupID: &gid, Group: &Group{ID: 12, Platform: PlatformOpenAI}}))
	// 未配置名单
	require.False(t, ClaudeRequestIDEnabledForAPIKey(&config.Config{}, anthropicKey))
	require.False(t, ClaudeRequestIDEnabledForAPIKey(nil, anthropicKey))
	// 无分组
	require.False(t, ClaudeRequestIDEnabledForAPIKey(cfg, &APIKey{}))
	require.False(t, ClaudeRequestIDEnabledForAPIKey(cfg, nil))
}

func TestGenerateClaudeRequestID(t *testing.T) {
	a := GenerateClaudeRequestID()
	b := GenerateClaudeRequestID()
	require.True(t, strings.HasPrefix(a, "req_"))
	require.LessOrEqual(t, len(a), maxClaudeRequestIDLen)
	require.NotEqual(t, a, b)
}

func TestObserveAnthropicMessageID(t *testing.T) {
	// 非流式 body：顶层 id
	o := &upstreamResponseModelObserver{}
	o.ObserveAnthropic([]byte(`{"model":"claude-opus-5-6","id":"msg_011CiGqoVrnsUZqzwdvocNPC","type":"message","role":"assistant","usage":{"input_tokens":10,"output_tokens":13,"speed":"standard"}}`))
	require.Equal(t, "msg_011CiGqoVrnsUZqzwdvocNPC", o.MessageID())

	// 流式：message_start 的 message.id；后续 tool_use 的 content_block id 不覆盖
	s := &upstreamResponseModelObserver{}
	s.ObserveAnthropic([]byte(`{"type":"message_start","message":{"id":"msg_stream_1","type":"message","model":"claude-opus-5-6","usage":{"input_tokens":1}}}`))
	s.ObserveAnthropic([]byte(`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"x","input":{}}}`))
	s.ObserveAnthropic([]byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`))
	require.Equal(t, "msg_stream_1", s.MessageID())

	// 没有 model 的 payload 不读取 id
	n := &upstreamResponseModelObserver{}
	n.ObserveAnthropic([]byte(`{"id":"toolu_only"}`))
	require.Empty(t, n.MessageID())

	var nilObserver *upstreamResponseModelObserver
	require.Empty(t, nilObserver.MessageID())
}

func TestClaudeMessageIDPtr(t *testing.T) {
	// 未命中名单（ctx 无 request-id）不记录
	require.Nil(t, claudeMessageIDPtr(context.Background(), "msg_1"))

	ctx := WithClaudeRequestID(context.Background(), "req_1")
	require.Nil(t, claudeMessageIDPtr(ctx, "  "))
	got := claudeMessageIDPtr(ctx, " msg_1 ")
	require.NotNil(t, got)
	require.Equal(t, "msg_1", *got)
	require.Len(t, *claudeMessageIDPtr(ctx, strings.Repeat("m", 300)), maxClaudeMessageIDLen)
}

func TestStampClaudeRequestID(t *testing.T) {
	log := &UsageLog{}
	stampClaudeRequestID(context.Background(), log)
	require.Nil(t, log.ClaudeRequestID)

	ctx := WithClaudeRequestID(context.Background(), "req_abc")
	stampClaudeRequestID(ctx, log)
	require.NotNil(t, log.ClaudeRequestID)
	require.Equal(t, "req_abc", *log.ClaudeRequestID)

	// 已有值不覆盖
	stampClaudeRequestID(WithClaudeRequestID(context.Background(), "req_other"), log)
	require.Equal(t, "req_abc", *log.ClaudeRequestID)

	// 超长截断到列宽
	long := &UsageLog{}
	stampClaudeRequestID(WithClaudeRequestID(context.Background(), strings.Repeat("x", 200)), long)
	require.Len(t, *long.ClaudeRequestID, maxClaudeRequestIDLen)
}

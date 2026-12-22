package service

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// ClaudeRequestIDResponseHeader 是返回给下游的响应头名（与 Anthropic 官方 API 同名）。
const ClaudeRequestIDResponseHeader = "request-id"

// maxClaudeRequestIDLen 与 usage_logs.claude_request_id VARCHAR(128) 对齐。
const maxClaudeRequestIDLen = 128

// maxClaudeMessageIDLen 与 usage_logs.claude_message_id VARCHAR(128) 对齐。
const maxClaudeMessageIDLen = 128

// ClaudeRequestIDEnabledForAPIKey 判断该 API Key 所属分组是否需要生成 request-id：
// 分组平台必须是 Claude（anthropic），且分组 ID 在 CLAUDE_REQUEST_ID_GROUP_IDS 名单内。
func ClaudeRequestIDEnabledForAPIKey(cfg *config.Config, apiKey *APIKey) bool {
	if cfg == nil || len(cfg.ClaudeRequestIDGroupIDs) == 0 || apiKey == nil || apiKey.Group == nil {
		return false
	}
	if apiKey.Group.Platform != PlatformAnthropic {
		return false
	}
	for _, id := range cfg.ClaudeRequestIDGroupIDs {
		if id == apiKey.Group.ID {
			return true
		}
	}
	return false
}

// GenerateClaudeRequestID 生成返回给下游的 request-id：官方风格 "req_" + 24 位 base59，
// 时间取当前时刻（见 claude_official_id.go）。总长 28 字符。
func GenerateClaudeRequestID() string {
	return newClaudeOfficialID("req_", claudeOfficialIDNow().UnixNano())
}

// WithClaudeRequestID 把 request-id 写入请求 ctx，供计费异步任务落库。
func WithClaudeRequestID(ctx context.Context, id string) context.Context {
	id = strings.TrimSpace(id)
	if ctx == nil || id == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxkey.ClaudeRequestID, id)
}

// ClaudeRequestIDFromContext 读取 ctx 中的 request-id，未设置时返回空串。
func ClaudeRequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(ctxkey.ClaudeRequestID).(string)
	return strings.TrimSpace(id)
}

// claudeMessageIDPtr 生成落库到 usage_logs.claude_message_id 的值：只有名单内分组
// （ctx 里有 request-id）才记录；超长截断到列宽。
func claudeMessageIDPtr(ctx context.Context, messageID string) *string {
	if ClaudeRequestIDFromContext(ctx) == "" {
		return nil
	}
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return nil
	}
	if len(messageID) > maxClaudeMessageIDLen {
		messageID = messageID[:maxClaudeMessageIDLen]
	}
	return &messageID
}

// stampClaudeRequestID 在 usage log 落库前填充 claude_request_id（已有值时不覆盖）。
func stampClaudeRequestID(ctx context.Context, usageLog *UsageLog) {
	if usageLog == nil || usageLog.ClaudeRequestID != nil {
		return
	}
	id := ClaudeRequestIDFromContext(ctx)
	if id == "" {
		return
	}
	if len(id) > maxClaudeRequestIDLen {
		id = id[:maxClaudeRequestIDLen]
	}
	usageLog.ClaudeRequestID = &id
}

package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// bindClaudeRequestID 对 CLAUDE_REQUEST_ID_GROUP_IDS 名单内的 Claude 分组，把 request-id
// 存进请求 ctx，供 usage 记录与报错记录落库；同时设置响应头。
// 优先复用 ClaudeRequestIDMiddleware 预先生成的 ID，保证响应头、报错 body 与落库值一致。
// 分组不在名单内时不做任何事。
func (h *GatewayHandler) bindClaudeRequestID(c *gin.Context, apiKey *service.APIKey) {
	if h == nil || c == nil || c.Request == nil {
		return
	}
	if !service.ClaudeRequestIDEnabledForAPIKey(h.cfg, apiKey) {
		return
	}
	id := c.GetString(claudeRequestIDCandidateKey)
	if id == "" {
		id = service.GenerateClaudeRequestID()
	}
	c.Header(service.ClaudeRequestIDResponseHeader, id)
	c.Set(claudeRequestIDEmittedKey, id)
	c.Request = c.Request.WithContext(service.WithClaudeRequestID(c.Request.Context(), id))
}

// claudeRequestIDForRequest 返回本次请求实际返回给下游的 request-id：
// 进入 handler 后存于请求 ctx；鉴权阶段被拒时只存在于 gin 上下文。
func claudeRequestIDForRequest(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if c.Request != nil {
		if id := service.ClaudeRequestIDFromContext(c.Request.Context()); id != "" {
			return id
		}
	}
	return c.GetString(claudeRequestIDEmittedKey)
}

// stampOpsClaudeRequestID 让报错记录带上同一个 request-id，便于按下游拿到的 ID 反查报错。
// 报错最终没有返回 request-id 时（body 里没有 request_id），不落库。
func stampOpsClaudeRequestID(c *gin.Context, entry *service.OpsInsertErrorLogInput) {
	if entry == nil || entry.ClaudeRequestID != "" {
		return
	}
	if c != nil && c.GetBool(claudeRequestIDSuppressedKey) {
		return
	}
	entry.ClaudeRequestID = claudeRequestIDForRequest(c)
}

// stampForwardClaudeMessageID 在提交 usage 任务前，把本次成功转发观测到的上游 message id
// 写进 ForwardResult。只对名单内分组（ctx 里已有 request-id）生效。
func stampForwardClaudeMessageID(c *gin.Context, result *service.ForwardResult) {
	if c == nil || c.Request == nil || result == nil {
		return
	}
	if service.ClaudeRequestIDFromContext(c.Request.Context()) == "" {
		return
	}
	result.UpstreamMessageID = service.ObservedUpstreamMessageID(c)
}

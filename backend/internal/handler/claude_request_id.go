package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// bindClaudeRequestID 对 CLAUDE_REQUEST_ID_GROUP_IDS 名单内的 Claude 分组生成 request-id：
// 写入响应头（必须在首字节写出前调用），并存进请求 ctx 供 usage 记录落库。
// 未命中配置时不做任何事。
func (h *GatewayHandler) bindClaudeRequestID(c *gin.Context, apiKey *service.APIKey) {
	if h == nil || c == nil || c.Request == nil {
		return
	}
	if !service.ClaudeRequestIDEnabledForAPIKey(h.cfg, apiKey) {
		return
	}
	id := service.GenerateClaudeRequestID()
	if id == "" {
		return
	}
	c.Header(service.ClaudeRequestIDResponseHeader, id)
	c.Request = c.Request.WithContext(service.WithClaudeRequestID(c.Request.Context(), id))
}

// stampOpsClaudeRequestID 让报错记录带上同一个 request-id，便于按下游拿到的 ID 反查报错。
func stampOpsClaudeRequestID(c *gin.Context, entry *service.OpsInsertErrorLogInput) {
	if c == nil || c.Request == nil || entry == nil || entry.ClaudeRequestID != "" {
		return
	}
	entry.ClaudeRequestID = service.ClaudeRequestIDFromContext(c.Request.Context())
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

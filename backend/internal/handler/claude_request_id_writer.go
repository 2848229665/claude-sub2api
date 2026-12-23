package handler

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	// claudeRequestIDCandidateKey 存本次请求预先生成的 request-id（还未确认分组是否命中）。
	claudeRequestIDCandidateKey = "claude_request_id_candidate"
	// claudeRequestIDEmittedKey 存已确认命中名单、实际返回给下游的 request-id。
	claudeRequestIDEmittedKey = "claude_request_id_emitted"
	// claudeRequestIDSuppressedKey 标记本次报错最终没有返回 request-id（body 里没有 request_id），
	// 报错记录据此不再落这个 ID。
	claudeRequestIDSuppressedKey = "claude_request_id_suppressed"

	claudeRequestIDPath = "/v1/messages"
)

// ClaudeRequestIDMiddleware 给名单内 Claude 分组的 /v1/messages 响应带上 request-id。
// request-id 只表示"下游看到的就是上游的响应"：
//   - 成功响应（含流式）带响应头 request-id，body 不改动；流式中途的 event: error 也不改动；
//   - HTTP 报错（4xx/5xx）的 JSON body 顶层有 request_id 时（上游原样返回的报错），
//     替换成同一个值，并带响应头；
//   - HTTP 报错的 body 里没有 request_id 时（sub2api 本地拦截、鉴权拒绝、改写后的报错、
//     上游的非 JSON 错误页、空 body），不带响应头，body 原样输出，报错记录也不落这个 ID。
//
// 注册在 apiKeyAuth 之前，鉴权拒绝也会经过这里（按上面的规则不带响应头）。分组是否命中在
// 第一次写响应时判断：此时要么已通过鉴权，要么鉴权在拒绝前已记录了识别出的 Key（Ops 回退 Key）。
// 未配置名单、非 POST /v1/messages 时完全不介入。
func ClaudeRequestIDMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cfg == nil || len(cfg.ClaudeRequestIDGroupIDs) == 0 || c.Request == nil ||
			c.Request.Method != http.MethodPost || c.FullPath() != claudeRequestIDPath {
			c.Next()
			return
		}
		w := &claudeRequestIDWriter{
			ResponseWriter: c.Writer,
			c:              c,
			cfg:            cfg,
			id:             service.GenerateClaudeRequestID(),
		}
		c.Set(claudeRequestIDCandidateKey, w.id)
		c.Writer = w
		defer func() {
			w.finish()
			c.Writer = w.ResponseWriter
		}()
		c.Next()
	}
}

// claudeRequestIDAPIKey 取本次请求识别出的 API Key：优先已鉴权的 Key，
// 鉴权早退时回退到鉴权记录的 Ops 回退 Key。
func claudeRequestIDAPIKey(c *gin.Context) *service.APIKey {
	if apiKey, ok := middleware2.GetAPIKeyFromContext(c); ok && apiKey != nil {
		return apiKey
	}
	if apiKey, ok := middleware2.GetOpsFallbackAPIKey(c); ok && apiKey != nil {
		return apiKey
	}
	return nil
}

// claudeRequestIDWriter 在真正写出响应前补 request-id 头；报错 JSON body 先缓冲，
// 结束时写入顶层 request_id 再输出。
type claudeRequestIDWriter struct {
	gin.ResponseWriter
	c   *gin.Context
	cfg *config.Config
	id  string

	resolved bool
	enabled  bool

	buffering bool
	buf       bytes.Buffer
	finished  bool
}

// resolve 判断分组是否命中（只判断一次），命中则设置响应头。
func (w *claudeRequestIDWriter) resolve() bool {
	if w.resolved {
		return w.enabled
	}
	w.resolved = true
	w.enabled = service.ClaudeRequestIDEnabledForAPIKey(w.cfg, claudeRequestIDAPIKey(w.c))
	if w.enabled {
		w.ResponseWriter.Header().Set(service.ClaudeRequestIDResponseHeader, w.id)
		w.c.Set(claudeRequestIDEmittedKey, w.id)
	}
	return w.enabled
}

// shouldBuffer：命中名单、状态码 >= 400、且不是 SSE 流时，缓冲 body 以便写入 request_id。
func (w *claudeRequestIDWriter) shouldBuffer() bool {
	if !w.resolve() || w.ResponseWriter.Written() {
		return false
	}
	if w.ResponseWriter.Status() < http.StatusBadRequest {
		return false
	}
	contentType := strings.ToLower(w.ResponseWriter.Header().Get("Content-Type"))
	return !strings.HasPrefix(contentType, "text/event-stream")
}

func (w *claudeRequestIDWriter) Write(p []byte) (int, error) {
	if w.buffering || w.shouldBuffer() {
		w.buffering = true
		return w.buf.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *claudeRequestIDWriter) WriteString(s string) (int, error) {
	if w.buffering || w.shouldBuffer() {
		w.buffering = true
		return w.buf.WriteString(s)
	}
	return w.ResponseWriter.WriteString(s)
}

// WriteHeaderNow：报错状态推迟到 finish 统一提交，保证 body 改写前响应头还没发出。
func (w *claudeRequestIDWriter) WriteHeaderNow() {
	if w.buffering {
		return
	}
	if w.resolve() && !w.ResponseWriter.Written() && w.ResponseWriter.Status() >= http.StatusBadRequest {
		return
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *claudeRequestIDWriter) Flush() {
	if w.buffering {
		return
	}
	w.resolve()
	w.ResponseWriter.Flush()
}

// Written：缓冲中视为已写出，避免上层以为还没响应而重复写第二份报错。
func (w *claudeRequestIDWriter) Written() bool {
	if w.buffering {
		return true
	}
	return w.ResponseWriter.Written()
}

func (w *claudeRequestIDWriter) Size() int {
	if w.buffering {
		return w.buf.Len()
	}
	return w.ResponseWriter.Size()
}

// finish 在请求处理结束时调用（响应头此时还没发出的只有报错响应）：
//   - 缓冲的报错 body 顶层有 request_id：替换后输出，保留响应头；
//   - 缓冲的报错 body 没有 request_id，或报错响应没有 body：去掉响应头，原样输出。
func (w *claudeRequestIDWriter) finish() {
	if w.finished {
		return
	}
	w.finished = true
	if !w.resolve() {
		return
	}
	if !w.buffering {
		if !w.ResponseWriter.Written() && w.ResponseWriter.Status() >= http.StatusBadRequest {
			w.suppress()
		}
		return
	}
	body := w.buf.Bytes()
	if rewritten, ok := replaceClaudeRequestIDInErrorBody(body, w.id); ok {
		body = rewritten
		w.ResponseWriter.Header().Del("Content-Length")
	} else {
		w.suppress()
	}
	_, _ = w.ResponseWriter.Write(body)
}

// suppress 撤回还没发出的 request-id 响应头，并标记报错记录不落这个 ID。
func (w *claudeRequestIDWriter) suppress() {
	w.ResponseWriter.Header().Del(service.ClaudeRequestIDResponseHeader)
	w.c.Set(claudeRequestIDSuppressedKey, true)
}

// replaceClaudeRequestIDInErrorBody 只替换报错 body 顶层已有的 request_id（例如上游原样透传的
// 官方报错），让它与响应头一致。body 里没有 request_id、不是合法 JSON 对象、或改写失败时，
// 一律返回 false，由调用方原样输出原始 body，绝不因此改变响应或报错。
func replaceClaudeRequestIDInErrorBody(body []byte, id string) ([]byte, bool) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' || !gjson.ValidBytes(trimmed) {
		return nil, false
	}
	if !gjson.GetBytes(trimmed, "request_id").Exists() {
		return nil, false
	}
	out, err := sjson.SetBytes(trimmed, "request_id", id)
	if err != nil {
		return nil, false
	}
	return out, true
}

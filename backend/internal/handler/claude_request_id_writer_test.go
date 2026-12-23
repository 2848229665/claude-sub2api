package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const testClaudeGroupID = int64(12)

func claudeRequestIDTestKey(groupID int64, platform string) *service.APIKey {
	gid := groupID
	return &service.APIKey{ID: 1, GroupID: &gid, Group: &service.Group{ID: groupID, Platform: platform}}
}

// newClaudeRequestIDTestEngine 模拟真实路由顺序：request-id 中间件 → 鉴权 → handler。
func newClaudeRequestIDTestEngine(cfg *config.Config, auth gin.HandlerFunc, h gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/v1/messages", ClaudeRequestIDMiddleware(cfg), auth, h)
	engine.POST("/v1/chat/completions", ClaudeRequestIDMiddleware(cfg), auth, h)
	return engine
}

func authOK(apiKey *service.APIKey) gin.HandlerFunc {
	return func(c *gin.Context) {
		middleware2.SetOpsFallbackAPIKey(c, apiKey)
		c.Set(string(middleware2.ContextKeyAPIKey), apiKey)
		c.Next()
	}
}

func doClaudeRequestIDRequest(engine *gin.Engine, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
	engine.ServeHTTP(rec, req)
	return rec
}

func listedCfg() *config.Config {
	return &config.Config{ClaudeRequestIDGroupIDs: []int64{testClaudeGroupID}}
}

func TestClaudeRequestIDMiddleware_SuccessHeaderOnlyBodyUntouched(t *testing.T) {
	var ctxID string
	gh := &GatewayHandler{cfg: listedCfg()}
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	engine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		gh.bindClaudeRequestID(c, apiKey)
		ctxID = service.ClaudeRequestIDFromContext(c.Request.Context())
		c.Data(http.StatusOK, "application/json", []byte(`{"id":"msg_1","type":"message"}`))
	})

	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	headerID := rec.Header().Get("request-id")
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, strings.HasPrefix(headerID, "req_"), headerID)
	// 落库用的 ctx 值与响应头是同一个 ID
	require.Equal(t, headerID, ctxID)
	// 成功 body 不加 request_id（官方也不带）
	require.Equal(t, `{"id":"msg_1","type":"message"}`, rec.Body.String())
}

func TestClaudeRequestIDMiddleware_AuthRejectionNoHeader(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	auth := func(c *gin.Context) {
		// 与 apiKeyAuth 一致：识别出 Key 后先记 Ops 回退 Key，再做余额检查并拒绝
		middleware2.SetOpsFallbackAPIKey(c, apiKey)
		middleware2.AbortWithError(c, http.StatusForbidden, "INSUFFICIENT_BALANCE", "Insufficient account balance")
	}
	engine := newClaudeRequestIDTestEngine(listedCfg(), auth, func(c *gin.Context) {
		t.Fatal("handler must not run")
	})

	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	require.Equal(t, http.StatusForbidden, rec.Code)
	// sub2api 自己拒绝的报错，body 里没有 request_id：不带响应头，body 不改动
	require.Empty(t, rec.Header().Get("request-id"))
	require.Equal(t, `{"code":"INSUFFICIENT_BALANCE","message":"Insufficient account balance"}`, rec.Body.String())
}

func TestClaudeRequestIDMiddleware_UpstreamErrorRequestIDOverwritten(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	upstream := `{"type":"error","error":{"type":"invalid_request_error","message":"bad"},"request_id":"req_UPSTREAM_REAL"}`
	engine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		c.Data(http.StatusBadRequest, "application/json", []byte(upstream))
	})

	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	headerID := rec.Header().Get("request-id")
	body := rec.Body.String()
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.NotContains(t, body, "req_UPSTREAM_REAL")
	require.Equal(t, headerID, gjson.Get(body, "request_id").String())
	require.Equal(t, "invalid_request_error", gjson.Get(body, "error.type").String())
	require.Equal(t, "bad", gjson.Get(body, "error.message").String())
}

func TestClaudeRequestIDMiddleware_ErrorBodyWithoutRequestIDNoHeader(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	gh := &GatewayHandler{cfg: listedCfg()}
	engine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		// handler 已绑定 request-id（并设置了响应头），随后返回本地生成的报错
		gh.bindClaudeRequestID(c, apiKey)
		gh.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "claude-haiku-5-5 does not support non-default temperature")
	})

	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Empty(t, rec.Header().Get("request-id"))
	require.Equal(t, `{"error":{"message":"claude-haiku-5-5 does not support non-default temperature","type":"invalid_request_error"},"type":"error"}`, rec.Body.String())
}

func TestClaudeRequestIDMiddleware_StreamUntouched(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	stream := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\"}}\n\n" +
		"event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n"
	engine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
		_, _ = c.Writer.WriteString(stream[:40])
		c.Writer.Flush()
		_, _ = c.Writer.WriteString(stream[40:])
		c.Writer.Flush()
	})

	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotEmpty(t, rec.Header().Get("request-id"))
	// 流式中途的 event: error 不改写（官方示例里也没有 request_id）
	require.Equal(t, stream, rec.Body.String())
}

func TestClaudeRequestIDMiddleware_NotListedOrNotClaude(t *testing.T) {
	upstream := `{"type":"error","error":{"type":"invalid_request_error","message":"bad"},"request_id":"req_UPSTREAM_REAL"}`
	cases := map[string]struct {
		cfg    *config.Config
		apiKey *service.APIKey
		path   string
	}{
		"group not in list":   {cfg: listedCfg(), apiKey: claudeRequestIDTestKey(99, service.PlatformAnthropic), path: "/v1/messages"},
		"listed but openai":   {cfg: listedCfg(), apiKey: claudeRequestIDTestKey(testClaudeGroupID, service.PlatformOpenAI), path: "/v1/messages"},
		"list not configured": {cfg: &config.Config{}, apiKey: claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic), path: "/v1/messages"},
		"other endpoint":      {cfg: listedCfg(), apiKey: claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic), path: "/v1/chat/completions"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			engine := newClaudeRequestIDTestEngine(tc.cfg, authOK(tc.apiKey), func(c *gin.Context) {
				c.Data(http.StatusBadRequest, "application/json", []byte(upstream))
			})
			rec := doClaudeRequestIDRequest(engine, tc.path)
			require.Empty(t, rec.Header().Get("request-id"))
			require.Equal(t, upstream, rec.Body.String())
		})
	}
}

func TestClaudeRequestIDMiddleware_UnknownKeyNoHeader(t *testing.T) {
	auth := func(c *gin.Context) {
		// Key 不存在：没有任何 Key 信息可判断分组
		middleware2.AbortWithError(c, http.StatusUnauthorized, "INVALID_API_KEY", "Invalid API key")
	}
	engine := newClaudeRequestIDTestEngine(listedCfg(), auth, func(c *gin.Context) {})
	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Empty(t, rec.Header().Get("request-id"))
	require.False(t, gjson.Get(rec.Body.String(), "request_id").Exists())
}

func TestClaudeRequestIDMiddleware_NonJSONAndEmptyErrorBodies(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)

	textEngine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		c.Data(http.StatusBadGateway, "text/plain", []byte("upstream gone"))
	})
	rec := doClaudeRequestIDRequest(textEngine, "/v1/messages")
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.Empty(t, rec.Header().Get("request-id"))
	require.Equal(t, "upstream gone", rec.Body.String())

	emptyEngine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		c.AbortWithStatus(http.StatusTooManyRequests)
	})
	rec = doClaudeRequestIDRequest(emptyEngine, "/v1/messages")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Empty(t, rec.Header().Get("request-id"))
	require.Empty(t, rec.Body.String())
}

// newClaudeRequestIDOpsTestEngine 模拟真实路由顺序：Ops 报错日志 → request-id 中间件 → 鉴权 → handler。
// Ops 报错日志在整个请求结束后才取 request-id。
func newClaudeRequestIDOpsTestEngine(auth gin.HandlerFunc, h gin.HandlerFunc, stamped *string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	ops := func(c *gin.Context) {
		c.Next()
		entry := &service.OpsInsertErrorLogInput{}
		stampOpsClaudeRequestID(c, entry)
		*stamped = entry.ClaudeRequestID
	}
	engine.POST("/v1/messages", ops, ClaudeRequestIDMiddleware(listedCfg()), auth, h)
	return engine
}

func TestClaudeRequestIDMiddleware_OpsStampFollowsReturnedHeader(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	gh := &GatewayHandler{cfg: listedCfg()}

	t.Run("upstream error with request_id", func(t *testing.T) {
		var stamped string
		engine := newClaudeRequestIDOpsTestEngine(authOK(apiKey), func(c *gin.Context) {
			gh.bindClaudeRequestID(c, apiKey)
			c.Data(http.StatusBadRequest, "application/json",
				[]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"bad"},"request_id":"req_UP"}`))
		}, &stamped)
		rec := doClaudeRequestIDRequest(engine, "/v1/messages")
		require.NotEmpty(t, rec.Header().Get("request-id"))
		require.Equal(t, rec.Header().Get("request-id"), stamped)
	})

	t.Run("local error without request_id", func(t *testing.T) {
		var stamped string
		engine := newClaudeRequestIDOpsTestEngine(authOK(apiKey), func(c *gin.Context) {
			gh.bindClaudeRequestID(c, apiKey)
			gh.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "local")
		}, &stamped)
		rec := doClaudeRequestIDRequest(engine, "/v1/messages")
		require.Empty(t, rec.Header().Get("request-id"))
		require.Empty(t, stamped)
	})

	t.Run("auth rejection", func(t *testing.T) {
		var stamped string
		auth := func(c *gin.Context) {
			middleware2.SetOpsFallbackAPIKey(c, apiKey)
			middleware2.AbortWithError(c, http.StatusForbidden, "INSUFFICIENT_BALANCE", "Insufficient account balance")
		}
		engine := newClaudeRequestIDOpsTestEngine(auth, func(c *gin.Context) {}, &stamped)
		rec := doClaudeRequestIDRequest(engine, "/v1/messages")
		require.Empty(t, rec.Header().Get("request-id"))
		require.Empty(t, stamped)
	})
}

func TestReplaceClaudeRequestIDInErrorBody(t *testing.T) {
	out, ok := replaceClaudeRequestIDInErrorBody([]byte(`  {"type":"error","error":{"type":"x"},"request_id":"req_OLD"}  `), "req_B")
	require.True(t, ok)
	require.Equal(t, "req_B", gjson.GetBytes(out, "request_id").String())
	require.Equal(t, "x", gjson.GetBytes(out, "error.type").String())

	// 只有嵌套层有 request_id、顶层没有：不动
	_, ok = replaceClaudeRequestIDInErrorBody([]byte(`{"error":{"request_id":"req_NESTED"}}`), "req_C")
	require.False(t, ok)

	// 没有 request_id、非 JSON、非对象、残缺 JSON、空 body：一律不动，也不报错
	for _, body := range []string{
		`{"type":"error","error":{"type":"x","message":"y"}}`,
		"", "not json", `["array"]`, `{"broken":`,
	} {
		_, ok = replaceClaudeRequestIDInErrorBody([]byte(body), "req_C")
		require.False(t, ok, body)
	}
}

func TestClaudeRequestIDMiddleware_BrokenJSONErrorBodyPassesThrough(t *testing.T) {
	apiKey := claudeRequestIDTestKey(testClaudeGroupID, service.PlatformAnthropic)
	broken := `{"type":"error","request_id":"req_X"`
	engine := newClaudeRequestIDTestEngine(listedCfg(), authOK(apiKey), func(c *gin.Context) {
		c.Data(http.StatusBadGateway, "application/json", []byte(broken))
	})
	rec := doClaudeRequestIDRequest(engine, "/v1/messages")
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.Empty(t, rec.Header().Get("request-id"))
	require.Equal(t, broken, rec.Body.String())
}

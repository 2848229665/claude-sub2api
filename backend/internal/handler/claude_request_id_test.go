package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newClaudeRequestIDTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	return c, rec
}

func TestBindClaudeRequestID_ConfiguredClaudeGroup(t *testing.T) {
	gid := int64(12)
	h := &GatewayHandler{cfg: &config.Config{ClaudeRequestIDGroupIDs: []int64{12}}}
	apiKey := &service.APIKey{GroupID: &gid, Group: &service.Group{ID: 12, Platform: service.PlatformAnthropic}}

	c, rec := newClaudeRequestIDTestContext()
	h.bindClaudeRequestID(c, apiKey)

	headerID := rec.Header().Get(service.ClaudeRequestIDResponseHeader)
	require.NotEmpty(t, headerID)
	require.Equal(t, headerID, service.ClaudeRequestIDFromContext(c.Request.Context()))

	// 计费异步任务的 ctx 必须带上同一个 ID
	usageCtx := usageRecordContext(c.Request.Context(), context.Background())
	require.Equal(t, headerID, service.ClaudeRequestIDFromContext(usageCtx))
}

func TestStampOpsClaudeRequestID(t *testing.T) {
	c, _ := newClaudeRequestIDTestContext()
	entry := &service.OpsInsertErrorLogInput{}
	stampOpsClaudeRequestID(c, entry)
	require.Empty(t, entry.ClaudeRequestID)

	c.Request = c.Request.WithContext(service.WithClaudeRequestID(c.Request.Context(), "req_err"))
	stampOpsClaudeRequestID(c, entry)
	require.Equal(t, "req_err", entry.ClaudeRequestID)
}

func TestStampForwardClaudeMessageID_OnlyForConfiguredGroups(t *testing.T) {
	// 未命中名单：不填
	c, _ := newClaudeRequestIDTestContext()
	result := &service.ForwardResult{}
	stampForwardClaudeMessageID(c, result)
	require.Empty(t, result.UpstreamMessageID)

	// 命中名单但本次没观测到 message id：保持为空，不 panic
	c.Request = c.Request.WithContext(service.WithClaudeRequestID(c.Request.Context(), "req_ok"))
	stampForwardClaudeMessageID(c, result)
	require.Empty(t, result.UpstreamMessageID)
	stampForwardClaudeMessageID(c, nil)
}

func TestBindClaudeRequestID_NotConfigured(t *testing.T) {
	gid := int64(12)
	apiKey := &service.APIKey{GroupID: &gid, Group: &service.Group{ID: 12, Platform: service.PlatformAnthropic}}

	for name, h := range map[string]*GatewayHandler{
		"no list":    {cfg: &config.Config{}},
		"other list": {cfg: &config.Config{ClaudeRequestIDGroupIDs: []int64{99}}},
		"nil cfg":    {},
	} {
		t.Run(name, func(t *testing.T) {
			c, rec := newClaudeRequestIDTestContext()
			h.bindClaudeRequestID(c, apiKey)
			require.Empty(t, rec.Header().Get(service.ClaudeRequestIDResponseHeader))
			require.Empty(t, service.ClaudeRequestIDFromContext(c.Request.Context()))
		})
	}
}

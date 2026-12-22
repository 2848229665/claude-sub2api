//go:build unit

package repository

import (
	"database/sql"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOpsInsertErrorLogArgsPreservesExplicitZeroUpstreamStatus(t *testing.T) {
	zero := 0
	args := opsInsertErrorLogArgs(&service.OpsInsertErrorLogInput{UpstreamStatusCode: &zero})

	require.Len(t, args, 39)
	encoded, ok := args[27].(sql.NullInt64)
	require.True(t, ok)
	require.True(t, encoded.Valid)
	require.Zero(t, encoded.Int64)
}

// claude_request_id 是最后一个参数；未命中名单时落 NULL，命中时原样写入。
func TestOpsInsertErrorLogArgsClaudeRequestID(t *testing.T) {
	absent := opsInsertErrorLogArgs(&service.OpsInsertErrorLogInput{})
	nullArg, ok := absent[len(absent)-1].(sql.NullString)
	require.True(t, ok)
	require.False(t, nullArg.Valid)

	present := opsInsertErrorLogArgs(&service.OpsInsertErrorLogInput{ClaudeRequestID: "req_err"})
	arg, ok := present[len(present)-1].(sql.NullString)
	require.True(t, ok)
	require.True(t, arg.Valid)
	require.Equal(t, "req_err", arg.String)
	require.Contains(t, insertOpsErrorLogSQL, "claude_request_id")
	require.Contains(t, insertOpsErrorLogSQL, "$39")
}

func TestOpsNullableIntPointerDistinguishesNilZeroAndStatus(t *testing.T) {
	missing := opsNullableIntPointer(nil).(sql.NullInt64)
	require.False(t, missing.Valid)

	zeroValue := 0
	zero := opsNullableIntPointer(&zeroValue).(sql.NullInt64)
	require.True(t, zero.Valid)
	require.Zero(t, zero.Int64)

	statusValue := 503
	status := opsNullableIntPointer(&statusValue).(sql.NullInt64)
	require.True(t, status.Valid)
	require.EqualValues(t, 503, status.Int64)
}

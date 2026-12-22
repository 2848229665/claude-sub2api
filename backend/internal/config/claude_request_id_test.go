package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseClaudeRequestIDGroupIDs(t *testing.T) {
	ids, err := parseClaudeRequestIDGroupIDs("")
	require.NoError(t, err)
	require.Nil(t, ids)

	ids, err = parseClaudeRequestIDGroupIDs("  ")
	require.NoError(t, err)
	require.Nil(t, ids)

	ids, err = parseClaudeRequestIDGroupIDs("12, 34,,12 ,56")
	require.NoError(t, err)
	require.Equal(t, []int64{12, 34, 56}, ids)

	_, err = parseClaudeRequestIDGroupIDs("12,abc")
	require.Error(t, err)

	_, err = parseClaudeRequestIDGroupIDs("0")
	require.Error(t, err)

	_, err = parseClaudeRequestIDGroupIDs("-3")
	require.Error(t, err)
}

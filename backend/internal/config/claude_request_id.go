package config

import (
	"fmt"
	"strconv"
	"strings"
)

// parseClaudeRequestIDGroupIDs 解析 CLAUDE_REQUEST_ID_GROUP_IDS（逗号分隔的分组 ID）。
// 空串返回 nil（功能关闭）；空白项忽略，重复项去重；非正整数视为配置错误，启动时直接报错，
// 避免名单写错后功能静默失效。
func parseClaudeRequestIDGroupIDs(raw string) ([]int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	seen := make(map[int64]struct{})
	ids := make([]int64, 0)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid CLAUDE_REQUEST_ID_GROUP_IDS entry %q: must be a positive integer group id", part)
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return ids, nil
}

-- 部分索引只覆盖非 NULL 行：未配置分组的请求不进索引、不增加写入开销；
-- CONCURRENTLY 避免建索引时阻塞热表写入。
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_claude_request_id
    ON usage_logs (claude_request_id)
    WHERE claude_request_id IS NOT NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_claude_message_id
    ON usage_logs (claude_message_id)
    WHERE claude_message_id IS NOT NULL;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_claude_request_id
    ON ops_error_logs (claude_request_id)
    WHERE claude_request_id IS NOT NULL;

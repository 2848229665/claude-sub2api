-- CLAUDE_REQUEST_ID_GROUP_IDS 名单内 Claude 分组的追踪标识，只落库，不在任何接口/页面展示：
--   usage_logs.claude_request_id     网关生成、通过响应头 request-id 返回给下游的标识
--   usage_logs.claude_message_id     上游响应声明的 message id（msg_...）
--   ops_error_logs.claude_request_id 报错请求返回给下游的 request-id
-- 均为可空、无默认值的列：PostgreSQL 只改元数据，不重写表、不长时间锁表。
-- 历史行与未命中配置的请求为 NULL（NULL 只占行头位图，不占数据空间）。
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS claude_request_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS claude_message_id VARCHAR(128);

ALTER TABLE ops_error_logs
    ADD COLUMN IF NOT EXISTS claude_request_id VARCHAR(128);

-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE audit_logs (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 actor_user_id BIGINT NOT NULL,
 action VARCHAR(64) NOT NULL,
 entity_type VARCHAR(32) NOT NULL,
 entity_id BIGINT NOT NULL,
 request_id CHAR(32) NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 INDEX audit_actor_time (actor_user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE audit_logs;

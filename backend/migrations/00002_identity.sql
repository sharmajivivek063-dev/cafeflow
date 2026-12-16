-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE users (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(100) NOT NULL,
 email VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 password_hash VARBINARY(100) NOT NULL,
 role VARCHAR(12) NOT NULL DEFAULT 'customer' CHECK (role IN ('customer','staff','admin')),
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
ALTER TABLE audit_logs ADD CONSTRAINT audit_actor_fk FOREIGN KEY (actor_user_id) REFERENCES users(id);
CREATE TABLE sessions (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT NOT NULL,
 access_hash BINARY(32) NOT NULL UNIQUE,
 refresh_hash BINARY(32) NOT NULL UNIQUE,
 access_until DATETIME(6) NOT NULL,
 refresh_until DATETIME(6) NOT NULL,
 INDEX sessions_expiry (refresh_until),
 FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB;
CREATE TABLE guest_sessions (
 token_hash BINARY(32) PRIMARY KEY,
 expires_at DATETIME(6) NOT NULL,
 INDEX guests_expiry (expires_at)
) ENGINE=InnoDB;
-- +goose Down
DROP TABLE guest_sessions;
DROP TABLE sessions;
ALTER TABLE audit_logs DROP FOREIGN KEY audit_actor_fk;
DROP TABLE users;

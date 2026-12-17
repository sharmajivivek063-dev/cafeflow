-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE inventory (
 product_id BIGINT PRIMARY KEY,
 available_qty INT NOT NULL CHECK (available_qty >= 0),
 reserved_qty INT NOT NULL DEFAULT 0 CHECK (reserved_qty >= 0),
 FOREIGN KEY (product_id) REFERENCES products(id)
) ENGINE=InnoDB;

CREATE TABLE orders (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 public_order_no CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
 user_id BIGINT NULL,
 guest_hash BINARY(32) NULL,
 guest_name VARCHAR(100) NULL,
 guest_mobile VARCHAR(16) NULL,
 tracking_hash BINARY(32) NULL UNIQUE,
 tracking_until DATETIME(6) NULL,
 fulfillment_status VARCHAR(20) NOT NULL CHECK (fulfillment_status IN ('PENDING_PAYMENT', 'CANCELLED', 'EXPIRED')),
 payment_status VARCHAR(20) NOT NULL CHECK (payment_status = 'PENDING'),
 subtotal_paise BIGINT NOT NULL CHECK (subtotal_paise >= 0),
 discount_paise BIGINT NOT NULL CHECK (discount_paise >= 0),
 tax_paise BIGINT NOT NULL CHECK (tax_paise >= 0),
 total_paise BIGINT NOT NULL,
 currency CHAR(3) NOT NULL CHECK (currency = 'INR'),
 pickup_at DATETIME(6) NOT NULL,
 reservation_until DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 CHECK (total_paise = subtotal_paise - discount_paise + tax_paise AND total_paise >= 0),
 CHECK ((user_id IS NULL) <> (guest_hash IS NULL)),
 INDEX orders_expiry (fulfillment_status, reservation_until, id),
 FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE order_items (
 order_id BIGINT NOT NULL,
 line_no INT NOT NULL,
 product_id BIGINT NOT NULL,
 product_name_snapshot VARCHAR(100) NOT NULL,
 selected_options JSON NOT NULL,
 quantity INT NOT NULL CHECK (quantity > 0),
 unit_price_paise BIGINT NOT NULL CHECK (unit_price_paise >= 0),
 line_total_paise BIGINT NOT NULL,
 CHECK (line_total_paise = unit_price_paise * quantity),
 PRIMARY KEY (order_id, line_no),
 FOREIGN KEY (order_id) REFERENCES orders(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE inventory_reservations (
 order_id BIGINT NOT NULL,
 product_id BIGINT NOT NULL,
 quantity INT NOT NULL CHECK (quantity > 0),
 released_at DATETIME(6) NULL,
 PRIMARY KEY (order_id, product_id),
 FOREIGN KEY (order_id) REFERENCES orders(id),
 FOREIGN KEY (product_id) REFERENCES inventory(product_id)
) ENGINE=InnoDB;
-- +goose Down
DROP TABLE inventory_reservations;
DROP TABLE order_items;
DROP TABLE orders;
DROP TABLE inventory;

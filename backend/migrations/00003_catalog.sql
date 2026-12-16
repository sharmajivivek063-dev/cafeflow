-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE categories (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(100) NOT NULL UNIQUE,
 sort_order INT NOT NULL CHECK (sort_order >= 0),
 is_active BOOLEAN NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 INDEX categories_public (is_active,sort_order,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE products (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 category_id BIGINT NOT NULL,
 name VARCHAR(100) NOT NULL,
 description VARCHAR(2000) NOT NULL,
 base_price_paise BIGINT NOT NULL CHECK (base_price_paise >= 0),
 is_available BOOLEAN NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 UNIQUE (category_id,name),
 INDEX products_public (is_available,id),
 FOREIGN KEY (category_id) REFERENCES categories(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE product_options (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 product_id BIGINT NOT NULL,
 name VARCHAR(100) NOT NULL,
 min_select INT NOT NULL,
 max_select INT NOT NULL,
 CHECK (min_select >= 0 AND max_select >= 1 AND min_select <= max_select),
 UNIQUE (product_id,name),
 FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE product_option_values (
 id BIGINT AUTO_INCREMENT PRIMARY KEY,
 option_id BIGINT NOT NULL,
 name VARCHAR(100) NOT NULL,
 price_delta_paise BIGINT NOT NULL CHECK (price_delta_paise >= 0),
 UNIQUE (option_id,name),
 FOREIGN KEY (option_id) REFERENCES product_options(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- +goose Down
DROP TABLE product_option_values;
DROP TABLE product_options;
DROP TABLE products;
DROP TABLE categories;

-- Use only with an isolated development database.
START TRANSACTION;
INSERT INTO categories (name, sort_order, is_active)
VALUES ('Coffee', 10, TRUE)
ON DUPLICATE KEY UPDATE id = id;
INSERT INTO products (category_id, name, description, base_price_paise, is_available)
SELECT id, 'South Indian Filter Coffee', 'Illustrative sample menu item.', 6500, TRUE
FROM categories WHERE name = 'Coffee'
ON DUPLICATE KEY UPDATE products.id = products.id;
COMMIT;

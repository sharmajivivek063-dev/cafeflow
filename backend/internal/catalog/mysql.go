package catalog

import (
	"context"
	"database/sql"
	"errors"

	driver "github.com/go-sql-driver/mysql"
)

type SQLRepository struct{ DB *sql.DB }

const productFields = "p.id,p.category_id,p.name,p.description,p.base_price_paise,p.is_available"
const categoryFields = "id,name,sort_order,is_active"

type scanner interface{ Scan(...any) error }

// scanCategory scans a single row into a Category struct and returns any error encountered during scanning.
func scanCategory(row scanner) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.Name, &c.SortOrder, &c.Active)
	return c, mapError(err)
}

// scanProduct scans a single row into a Product struct and returns any error encountered during scanning.
func scanProduct(row scanner) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Description, &p.Price, &p.Available)
	return p, mapError(err)
}

func (r SQLRepository) Categories(ctx context.Context, admin bool, p Page) ([]Category, error) {
	query := `
		SELECT ` + categoryFields + `
		FROM categories
		WHERE (? OR is_active = 1)
		ORDER BY sort_order, id
		LIMIT ? OFFSET ?`
	rows, err := r.DB.QueryContext(ctx, query, admin, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r SQLRepository) Category(ctx context.Context, admin bool, id int64) (Category, error) {
	query := `
		SELECT ` + categoryFields + `
		FROM categories
		WHERE id = ? AND (? OR is_active = 1)`
	return scanCategory(r.DB.QueryRowContext(ctx, query, id, admin))
}
func (r SQLRepository) Products(ctx context.Context, admin bool, category int64, p Page) ([]Product, error) {
	query := `
		SELECT ` + productFields + `
		FROM products p
		JOIN categories c ON c.id = p.category_id
		WHERE (? OR (c.is_active = 1 AND p.is_available = 1)) AND (? = 0 OR p.category_id = ?)
		ORDER BY p.id
		LIMIT ? OFFSET ?`
	rows, err := r.DB.QueryContext(ctx, query, admin, category, category, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Product{}
	for rows.Next() {
		item, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
func (r SQLRepository) Product(ctx context.Context, admin bool, id int64) (Product, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Product{}, err
	}
	defer tx.Rollback()
	item, err := ReadProduct(ctx, tx, admin, id, false)
	if err != nil {
		return item, err
	}
	return item, tx.Commit()
}

// ReadProduct loads a product and its options in the caller's transaction.
// Checkout uses a shared lock so menu edits cannot change a product while it is ordered.
func ReadProduct(ctx context.Context, tx *sql.Tx, admin bool, id int64, lock bool) (Product, error) {
	query := `
		SELECT ` + productFields + `
		FROM products p
		JOIN categories c ON c.id = p.category_id
		WHERE p.id = ? AND (? OR (c.is_active = 1 AND p.is_available = 1))`
	if lock {
		query += " FOR SHARE"
	}
	item, err := scanProduct(tx.QueryRowContext(ctx, query, id, admin))
	if err != nil {
		return item, err
	}
	item.Options, err = readOptions(ctx, tx, id)
	return item, err
}

func readOptions(ctx context.Context, tx *sql.Tx, id int64) ([]Option, error) {
	query := `
		SELECT o.id, o.name, o.min_select, o.max_select, v.id, v.name, v.price_delta_paise
		FROM product_options o
		JOIN product_option_values v ON v.option_id = o.id
		WHERE o.product_id = ?
		ORDER BY o.id, v.id`
	rows, err := tx.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var options []Option
	for rows.Next() {
		var o Option
		var v Value
		if err := rows.Scan(&o.ID, &o.Name, &o.Min, &o.Max, &v.ID, &v.Name, &v.Delta); err != nil {
			return nil, err
		}
		if len(options) == 0 || options[len(options)-1].ID != o.ID {
			options = append(options, o)
		}
		current := &options[len(options)-1]
		current.Values = append(current.Values, v)
	}
	return options, rows.Err()
}

func (r SQLRepository) SaveCategory(ctx context.Context, a Actor, id int64, in CategoryInput) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id == 0 {
		query := `
			INSERT INTO categories (name, sort_order, is_active)
			VALUES (?, ?, ?)`
		id, err = insert(ctx, tx, query, in.Name, in.SortOrder, in.Active)
	} else {
		query := `
			UPDATE categories
			SET name = ?, sort_order = ?, is_active = ?
			WHERE id = ?`
		err = change(ctx, tx, query, in.Name, in.SortOrder, in.Active, id)
	}
	if err != nil {
		return 0, err
	}
	return id, commitAudit(ctx, tx, a, "save", "category", id)
}

func (r SQLRepository) SaveProduct(ctx context.Context, a Actor, id int64, in ProductInput) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id == 0 {
		query := `
			INSERT INTO products (category_id, name, description, base_price_paise, is_available)
			VALUES (?, ?, ?, ?, ?)`
		id, err = insert(ctx, tx, query, in.CategoryID, in.Name, in.Description, in.Price, in.Available)
	} else {
		query := `
			UPDATE products
			SET category_id = ?, name = ?, description = ?, base_price_paise = ?, is_available = ?
			WHERE id = ?`
		err = change(ctx, tx, query,
			in.CategoryID, in.Name, in.Description, in.Price, in.Available, id)
		if err == nil {
			deleteOptionsQuery := `
				DELETE FROM product_options
				WHERE product_id = ?`
			_, err = tx.ExecContext(ctx, deleteOptionsQuery, id)
		}
	}
	if err != nil {
		return 0, err
	}
	for _, o := range in.Options {
		optionQuery := `
			INSERT INTO product_options (product_id, name, min_select, max_select)
			VALUES (?, ?, ?, ?)`
		optionID, err := insert(ctx, tx, optionQuery, id, o.Name, o.Min, o.Max)
		if err != nil {
			return 0, err
		}
		for _, v := range o.Values {
			valueQuery := `
				INSERT INTO product_option_values (option_id, name, price_delta_paise)
				VALUES (?, ?, ?)`
			if _, err = insert(ctx, tx, valueQuery, optionID, v.Name, v.Delta); err != nil {
				return 0, err
			}
		}
	}
	return id, commitAudit(ctx, tx, a, "save", "product", id)
}
func (r SQLRepository) DeleteCategory(ctx context.Context, a Actor, id int64) error {
	query := `
		DELETE FROM categories
		WHERE id = ?`
	return r.remove(ctx, a, id, "category", query)
}
func (r SQLRepository) DeleteProduct(ctx context.Context, a Actor, id int64) error {
	query := `
		DELETE FROM products
		WHERE id = ?`
	return r.remove(ctx, a, id, "product", query)
}
func (r SQLRepository) remove(ctx context.Context, a Actor, id int64, entity, query string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(ctx, tx, query, id); err != nil {
		return err
	}
	return commitAudit(ctx, tx, a, "delete", entity, id)
}
func commitAudit(ctx context.Context, tx *sql.Tx, a Actor, action, entity string, id int64) error {
	query := `
		INSERT INTO audit_logs (actor_user_id, action, entity_type, entity_id, request_id)
		VALUES (?, ?, ?, ?, ?)`
	_, err := tx.ExecContext(ctx, query,
		a.UserID, action, entity, id, a.RequestID)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func insert(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, mapError(err)
	}
	return result.LastInsertId()
}
func change(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return mapError(err)
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrMissing
	}
	return err
}
func mapError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	var dbErr *driver.MySQLError
	if errors.As(err, &dbErr) {
		switch dbErr.Number {
		case 1062, 1451, 1452:
			return ErrConflict
		}
	}
	return err
}

package orders

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"cafeflow/internal/catalog"
)

func (r SQLRepository) setStock(ctx context.Context, actor catalog.Actor, productID, available int64) (Stock, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Stock{}, err
	}
	defer tx.Rollback()
	productQuery := `
		SELECT id
		FROM products
		WHERE id = ?
		FOR UPDATE`
	if err := tx.QueryRowContext(ctx, productQuery, productID).Scan(&productID); err != nil {
		return Stock{}, missing(err)
	}
	updateQuery := `
		INSERT INTO inventory (product_id, available_qty)
		VALUES (?, ?)
		ON DUPLICATE KEY UPDATE available_qty = ?`
	if _, err := tx.ExecContext(ctx, updateQuery, productID, available, available); err != nil {
		return Stock{}, err
	}
	stock := Stock{ProductID: productID, Available: available}
	stockQuery := `
		SELECT reserved_qty
		FROM inventory
		WHERE product_id = ?`
	if err := tx.QueryRowContext(ctx, stockQuery, productID).Scan(&stock.Reserved); err != nil {
		return Stock{}, err
	}
	auditQuery := `
		INSERT INTO audit_logs (actor_user_id, action, entity_type, entity_id, request_id)
		VALUES (?, 'set_stock', 'inventory', ?, ?)`
	if _, err := tx.ExecContext(ctx, auditQuery, actor.UserID, productID, actor.RequestID); err != nil {
		return Stock{}, err
	}
	return stock, tx.Commit()
}

func (r SQLRepository) cancel(ctx context.Context, owner Principal, number string, now time.Time) error {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	query := `
		SELECT id, fulfillment_status, reservation_until
		FROM orders
		WHERE public_order_no = ? AND (user_id = ? OR guest_hash = ?)
		FOR UPDATE`
	var id int64
	var state string
	var until time.Time
	err = tx.QueryRowContext(ctx, query, number, owner.UserID, owner.GuestHash).Scan(&id, &state, &until)
	if err != nil {
		return missing(err)
	}
	switch state {
	case Cancelled:
		return nil
	case PendingPayment:
	default:
		return ErrState
	}
	target := Cancelled
	if !until.After(now) {
		target = Expired
	}
	if err := finish(ctx, tx, id, target, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if target == Expired {
		return ErrState
	}
	return nil
}

func (r SQLRepository) expire(ctx context.Context, now time.Time) error {
	for range 100 {
		changed, err := r.expireNext(ctx, now)
		if err != nil || !changed {
			return err
		}
	}
	return nil
}

func (r SQLRepository) expireNext(ctx context.Context, now time.Time) (bool, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	query := `
		SELECT id
		FROM orders
		WHERE fulfillment_status = ? AND reservation_until <= ?
		ORDER BY reservation_until, id
		LIMIT 1 FOR UPDATE SKIP LOCKED`
	var id int64
	err = tx.QueryRowContext(ctx, query, PendingPayment, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := finish(ctx, tx, id, Expired, now); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// finish changes a locked pending order and releases its stock in the same transaction.
func finish(ctx context.Context, tx *sql.Tx, id int64, target string, now time.Time) error {
	selectQuery := `
		SELECT product_id, quantity
		FROM inventory_reservations
		WHERE order_id = ? AND released_at IS NULL
		ORDER BY product_id`
	rows, err := tx.QueryContext(ctx, selectQuery, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var tracked []reservation
	for rows.Next() {
		var item reservation
		if err := rows.Scan(&item.productID, &item.quantity); err != nil {
			return err
		}
		tracked = append(tracked, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	releaseQuery := `
		UPDATE inventory
		SET available_qty = available_qty + ?, reserved_qty = reserved_qty - ?
		WHERE product_id = ?`
	for _, item := range tracked {
		if _, err := tx.ExecContext(ctx, releaseQuery, item.quantity, item.quantity, item.productID); err != nil {
			return err
		}
	}
	reservationsQuery := `
		UPDATE inventory_reservations
		SET released_at = ?
		WHERE order_id = ? AND released_at IS NULL`
	if _, err := tx.ExecContext(ctx, reservationsQuery, now, id); err != nil {
		return err
	}
	orderQuery := `
		UPDATE orders
		SET fulfillment_status = ?
		WHERE id = ? AND fulfillment_status = ?`
	result, err := tx.ExecContext(ctx, orderQuery, target, id, PendingPayment)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return ErrState
	}
	return err
}

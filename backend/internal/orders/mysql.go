package orders

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"cafeflow/internal/catalog"
)

type SQLRepository struct{ DB *sql.DB }

func (r SQLRepository) quote(ctx context.Context, cart Cart) (Quote, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Quote{}, err
	}
	defer tx.Rollback()
	quote, _, err := priceCart(ctx, tx, cart, false)
	if err != nil {
		return Quote{}, err
	}
	return quote, tx.Commit()
}

type reservation struct {
	productID int64
	quantity  int64
}

func priceCart(ctx context.Context, tx *sql.Tx, cart Cart, lock bool) (Quote, []reservation, error) {
	quantities, ids := requestedStock(cart)
	products := make(map[int64]catalog.Product, len(ids))
	var tracked []reservation
	stockQuery := `
		SELECT available_qty
		FROM inventory
		WHERE product_id = ?`
	for _, id := range ids {
		product, err := catalog.ReadProduct(ctx, tx, false, id, lock)
		if errors.Is(err, catalog.ErrMissing) {
			return Quote{}, nil, ErrUnavailable
		}
		if err != nil {
			return Quote{}, nil, err
		}
		products[id] = product
		var available int64
		err = tx.QueryRowContext(ctx, stockQuery, id).Scan(&available)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Quote{}, nil, err
		}
		if available < quantities[id] {
			return Quote{}, nil, ErrStock
		}
		tracked = append(tracked, reservation{id, quantities[id]})
	}
	quote := Quote{Items: make([]Line, 0, len(cart.Items)), PickupAt: cart.PickupAt.UTC(), Currency: "INR"}
	for _, item := range cart.Items {
		line, err := priceLine(item, products[item.ProductID])
		if err != nil {
			return Quote{}, nil, err
		}
		quote.Subtotal += line.Total
		quote.Items = append(quote.Items, line)
	}
	quote.Total = quote.Subtotal
	return quote, tracked, nil
}

func (r SQLRepository) create(ctx context.Context, owner Principal, in Checkout, now time.Time) (Order, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback()
	quote, tracked, err := priceCart(ctx, tx, in.Cart, true)
	if err != nil {
		return Order{}, err
	}
	if quote.Total != *in.ExpectedTotal {
		return Order{}, ErrPriceChanged
	}

	var number [16]byte
	rand.Read(number[:])
	order := Order{Quote: quote, Number: hex.EncodeToString(number[:]), Fulfillment: PendingPayment,
		Payment: "PENDING", CreatedAt: now, ReservedUntil: now.Add(reservationTTL)}
	var userID, guestHash, guestName, guestMobile, trackingHash, trackingUntil any
	if owner.UserID != 0 {
		userID = owner.UserID
	} else {
		var token [32]byte
		rand.Read(token[:])
		order.TrackingToken = base64.RawURLEncoding.EncodeToString(token[:])
		hash := sha256.Sum256(token[:])
		guestHash, guestName, guestMobile = owner.GuestHash, in.GuestName, in.GuestMobile
		trackingHash, trackingUntil = hash[:], order.PickupAt.Add(24*time.Hour)
	}
	query := `
		INSERT INTO orders (public_order_no, user_id, guest_hash, guest_name, guest_mobile, tracking_hash, tracking_until,
			fulfillment_status, payment_status, subtotal_paise, discount_paise, tax_paise, total_paise, currency,
			pickup_at, reservation_until, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	result, err := tx.ExecContext(ctx, query, order.Number, userID, guestHash, guestName, guestMobile, trackingHash, trackingUntil,
		order.Fulfillment, order.Payment, order.Subtotal, order.Discount, order.Tax, order.Total, order.Currency,
		order.PickupAt, order.ReservedUntil, order.CreatedAt)
	if err != nil {
		return Order{}, err
	}
	orderID, err := result.LastInsertId()
	if err != nil {
		return Order{}, err
	}
	if err := reserve(ctx, tx, orderID, tracked); err != nil {
		return Order{}, err
	}
	lineQuery := `
		INSERT INTO order_items (order_id, line_no, product_id, product_name_snapshot, selected_options, quantity, unit_price_paise, line_total_paise)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	for i, line := range order.Items {
		options, err := json.Marshal(line.Options)
		if err != nil {
			return Order{}, err
		}
		if _, err := tx.ExecContext(ctx, lineQuery, orderID, i, line.ProductID, line.Name, string(options), line.Quantity, line.UnitPrice, line.Total); err != nil {
			return Order{}, err
		}
	}
	return order, tx.Commit()
}

func reserve(ctx context.Context, tx *sql.Tx, orderID int64, tracked []reservation) error {
	updateQuery := `
		UPDATE inventory
		SET available_qty = available_qty - ?, reserved_qty = reserved_qty + ?
		WHERE product_id = ? AND available_qty >= ?`
	insertQuery := `
		INSERT INTO inventory_reservations (order_id, product_id, quantity)
		VALUES (?, ?, ?)`
	for _, item := range tracked {
		result, err := tx.ExecContext(ctx, updateQuery, item.quantity, item.quantity, item.productID, item.quantity)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrStock
		}
		if _, err := tx.ExecContext(ctx, insertQuery, orderID, item.productID, item.quantity); err != nil {
			return err
		}
	}
	return nil
}

func (r SQLRepository) get(ctx context.Context, owner Principal, number string) (Order, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback()
	query := `
		SELECT id, public_order_no, fulfillment_status, payment_status, pickup_at, reservation_until, created_at,
			subtotal_paise, discount_paise, tax_paise, total_paise, currency
		FROM orders
		WHERE public_order_no = ? AND (user_id = ? OR guest_hash = ?)`
	var order Order
	var orderID int64
	err = tx.QueryRowContext(ctx, query, number, owner.UserID, owner.GuestHash).Scan(&orderID, &order.Number, &order.Fulfillment,
		&order.Payment, &order.PickupAt, &order.ReservedUntil, &order.CreatedAt, &order.Subtotal, &order.Discount, &order.Tax, &order.Total, &order.Currency)
	if err != nil {
		return Order{}, missing(err)
	}
	lineQuery := `
		SELECT product_id, product_name_snapshot, selected_options, quantity, unit_price_paise, line_total_paise
		FROM order_items
		WHERE order_id = ?
		ORDER BY line_no`
	rows, err := tx.QueryContext(ctx, lineQuery, orderID)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	order.Items = []Line{}
	for rows.Next() {
		var line Line
		var options []byte
		if err := rows.Scan(&line.ProductID, &line.Name, &options, &line.Quantity, &line.UnitPrice, &line.Total); err != nil {
			return Order{}, err
		}
		if err := json.Unmarshal(options, &line.Options); err != nil {
			return Order{}, err
		}
		order.Items = append(order.Items, line)
	}
	if err := rows.Err(); err != nil {
		return Order{}, err
	}
	return order, tx.Commit()
}

func (r SQLRepository) track(ctx context.Context, token string, now time.Time) (PickupStatus, error) {
	if len(token) != 43 {
		return PickupStatus{}, ErrMissing
	}
	value, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return PickupStatus{}, ErrMissing
	}
	hash := sha256.Sum256(value)
	query := `
		SELECT public_order_no, fulfillment_status, payment_status, pickup_at
		FROM orders
		WHERE tracking_hash = ? AND tracking_until > ?`
	var status PickupStatus
	err = r.DB.QueryRowContext(ctx, query, hash[:], now).Scan(&status.Number, &status.Fulfillment, &status.Payment, &status.PickupAt)
	return status, missing(err)
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	return err
}

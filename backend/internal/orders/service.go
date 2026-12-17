package orders

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"cafeflow/internal/catalog"
)

var (
	ErrInvalid      = errors.New("invalid checkout input")
	ErrUnavailable  = errors.New("product unavailable")
	ErrStock        = errors.New("insufficient stock")
	ErrPriceChanged = errors.New("order total changed")
	ErrMissing      = errors.New("order not found")
	ErrState        = errors.New("order cannot transition")
	mobilePattern   = regexp.MustCompile(`^\+?[0-9]{10,15}$`)
	pickupZone      = time.FixedZone("IST", 5*3600+30*60)
)

const (
	PendingPayment = "PENDING_PAYMENT"
	Cancelled      = "CANCELLED"
	Expired        = "EXPIRED"
	reservationTTL = 10 * time.Minute
	pickupInterval = 15 * time.Minute
	pickupDays     = 7
	pickupOpen     = 9
	pickupClose    = 18
)

type Principal struct {
	UserID    int64
	GuestHash []byte
}

type CartItem struct {
	ProductID int64   `json:"product_id"`
	Quantity  int64   `json:"quantity"`
	ValueIDs  []int64 `json:"option_value_ids"`
}

type Cart struct {
	Items    []CartItem `json:"items"`
	PickupAt time.Time  `json:"pickup_at"`
}

type Checkout struct {
	Cart
	ExpectedTotal *int64 `json:"expected_total_paise"`
	GuestName     string `json:"guest_name"`
	GuestMobile   string `json:"guest_mobile"`
}

type Selection struct {
	OptionID   int64  `json:"option_id"`
	OptionName string `json:"option_name"`
	ValueID    int64  `json:"value_id"`
	ValueName  string `json:"value_name"`
	Delta      int64  `json:"price_delta_paise"`
}

type Line struct {
	ProductID int64       `json:"product_id"`
	Name      string      `json:"name"`
	Options   []Selection `json:"options"`
	Quantity  int64       `json:"quantity"`
	UnitPrice int64       `json:"unit_price_paise"`
	Total     int64       `json:"line_total_paise"`
}

type Quote struct {
	Items    []Line    `json:"items"`
	PickupAt time.Time `json:"pickup_at"`
	Subtotal int64     `json:"subtotal_paise"`
	Discount int64     `json:"discount_paise"`
	Tax      int64     `json:"tax_paise"`
	Total    int64     `json:"total_paise"`
	Currency string    `json:"currency"`
}

type Order struct {
	Quote
	Number        string    `json:"public_order_no"`
	Fulfillment   string    `json:"fulfillment_status"`
	Payment       string    `json:"payment_status"`
	ReservedUntil time.Time `json:"reservation_until"`
	CreatedAt     time.Time `json:"created_at"`
	TrackingToken string    `json:"tracking_token,omitempty"`
}

type PickupStatus struct {
	Number      string    `json:"public_order_no"`
	Fulfillment string    `json:"fulfillment_status"`
	Payment     string    `json:"payment_status"`
	PickupAt    time.Time `json:"pickup_at"`
}

type Stock struct {
	ProductID int64 `json:"product_id"`
	Available int64 `json:"available_qty"`
	Reserved  int64 `json:"reserved_qty"`
}

type Service struct {
	repo SQLRepository
	now  func() time.Time
}

func New(repo SQLRepository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

func (s *Service) PickupTimes() []time.Time {
	now := s.now()
	local := now.In(pickupZone)
	day := time.Date(local.Year(), local.Month(), local.Day(), pickupOpen, 0, 0, 0, pickupZone)
	times := make([]time.Time, 0, pickupDays*(pickupClose-pickupOpen)*4)
	for i := range pickupDays {
		start := day.AddDate(0, 0, i)
		for slot := start; slot.Before(start.Add((pickupClose - pickupOpen) * time.Hour)); slot = slot.Add(pickupInterval) {
			if validPickup(now, slot) {
				times = append(times, slot)
			}
		}
	}
	return times
}

func validPickup(now, pickup time.Time) bool {
	local := pickup.In(pickupZone)
	today := now.In(pickupZone)
	end := time.Date(today.Year(), today.Month(), today.Day()+pickupDays, 0, 0, 0, 0, pickupZone)
	return !pickup.Before(now.Add(pickupInterval)) && pickup.Before(end) &&
		local.Hour() >= pickupOpen && local.Hour() < pickupClose &&
		local.Minute()%15 == 0 && local.Second() == 0 && local.Nanosecond() == 0
}

func (s *Service) Quote(ctx context.Context, cart Cart) (Quote, error) {
	if !validCart(cart, s.now()) {
		return Quote{}, ErrInvalid
	}
	return s.repo.quote(ctx, cart)
}

func (s *Service) Create(ctx context.Context, owner Principal, in Checkout) (Order, error) {
	now := s.now().UTC().Truncate(time.Microsecond)
	if !validCart(in.Cart, now) || in.ExpectedTotal == nil || *in.ExpectedTotal < 0 {
		return Order{}, ErrInvalid
	}
	if owner.UserID == 0 {
		in.GuestName = strings.TrimSpace(in.GuestName)
		in.GuestMobile = strings.TrimSpace(in.GuestMobile)
		if len(owner.GuestHash) != 32 || in.GuestName == "" || utf8.RuneCountInString(in.GuestName) > 100 ||
			!mobilePattern.MatchString(in.GuestMobile) {
			return Order{}, ErrInvalid
		}
	} else if in.GuestName != "" || in.GuestMobile != "" {
		return Order{}, ErrInvalid
	}
	return s.repo.create(ctx, owner, in, now)
}

func (s *Service) Get(ctx context.Context, owner Principal, number string) (Order, error) {
	return s.repo.get(ctx, owner, number)
}

func (s *Service) Track(ctx context.Context, token string) (PickupStatus, error) {
	return s.repo.track(ctx, token, s.now().UTC())
}

func (s *Service) Cancel(ctx context.Context, owner Principal, number string) error {
	return s.repo.cancel(ctx, owner, number, s.now().UTC())
}

func (s *Service) Expire(ctx context.Context) error {
	return s.repo.expire(ctx, s.now().UTC())
}

func (s *Service) SetStock(ctx context.Context, actor catalog.Actor, productID, available int64) (Stock, error) {
	if available < 0 || available > 1_000_000 {
		return Stock{}, ErrInvalid
	}
	return s.repo.setStock(ctx, actor, productID, available)
}

func validCart(cart Cart, now time.Time) bool {
	if len(cart.Items) == 0 || len(cart.Items) > 20 || !validPickup(now, cart.PickupAt) {
		return false
	}
	var total int64
	for _, item := range cart.Items {
		if item.ProductID < 1 || item.Quantity < 1 || item.Quantity > 20 || len(item.ValueIDs) > 288 {
			return false
		}
		total += item.Quantity
	}
	return total <= 100
}

func requestedStock(cart Cart) (map[int64]int64, []int64) {
	quantities := make(map[int64]int64)
	var ids []int64
	for _, item := range cart.Items {
		if quantities[item.ProductID] == 0 {
			ids = append(ids, item.ProductID)
		}
		quantities[item.ProductID] += item.Quantity
	}
	slices.Sort(ids)
	return quantities, ids
}

func priceLine(item CartItem, product catalog.Product) (Line, error) {
	line := Line{ProductID: product.ID, Name: product.Name, Options: []Selection{}, Quantity: item.Quantity, UnitPrice: product.Price}
	selected := make(map[int64]bool, len(item.ValueIDs))
	for _, id := range item.ValueIDs {
		if id <= 0 || selected[id] {
			return Line{}, ErrInvalid
		}
		selected[id] = true
	}
	for _, group := range product.Options {
		count := 0
		for _, value := range group.Values {
			if selected[value.ID] {
				line.Options = append(line.Options, Selection{group.ID, group.Name, value.ID, value.Name, value.Delta})
				line.UnitPrice += value.Delta
				delete(selected, value.ID)
				count++
			}
		}
		if count < group.Min || count > group.Max {
			return Line{}, ErrInvalid
		}
	}
	if len(selected) != 0 {
		return Line{}, ErrInvalid
	}
	line.Total = line.UnitPrice * line.Quantity
	return line, nil
}

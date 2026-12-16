package catalog

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid catalog input")
	ErrMissing  = errors.New("catalog entry not found")
	ErrConflict = errors.New("catalog name or reference conflicts")
)

type CategoryInput struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"is_active"`
}
type Category struct {
	ID int64 `json:"id"`
	CategoryInput
}
type ProductInput struct {
	CategoryID  int64         `json:"category_id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Price       int64         `json:"base_price_paise"`
	Available   bool          `json:"is_available"`
	Options     []OptionInput `json:"options,omitempty"`
}
type OptionInput struct {
	Name   string       `json:"name"`
	Min    int          `json:"min_select"`
	Max    int          `json:"max_select"`
	Values []ValueInput `json:"values"`
}
type ValueInput struct {
	Name  string `json:"name"`
	Delta int64  `json:"price_delta_paise"`
}
type Product struct {
	ID          int64    `json:"id"`
	CategoryID  int64    `json:"category_id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Price       int64    `json:"base_price_paise"`
	Available   bool     `json:"is_available"`
	Options     []Option `json:"options,omitempty"`
}
type Option struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Min    int     `json:"min_select"`
	Max    int     `json:"max_select"`
	Values []Value `json:"values"`
}
type Value struct {
	ID int64 `json:"id"`
	ValueInput
}
type Page struct{ Limit, Offset int }
type Actor struct {
	UserID    int64
	RequestID string
}

type Repository interface {
	Categories(context.Context, bool, Page) ([]Category, error)
	Products(context.Context, bool, int64, Page) ([]Product, error)
	Product(context.Context, bool, int64) (Product, error)
	Category(context.Context, bool, int64) (Category, error)
	SaveCategory(context.Context, Actor, int64, CategoryInput) (int64, error)
	SaveProduct(context.Context, Actor, int64, ProductInput) (int64, error)
	DeleteCategory(context.Context, Actor, int64) error
	DeleteProduct(context.Context, Actor, int64) error
}

type Service struct{ repo Repository }

func New(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Categories(ctx context.Context, admin bool, p Page) ([]Category, error) {
	if !validPage(p) {
		return nil, ErrInvalid
	}
	return s.repo.Categories(ctx, admin, p)
}
func (s *Service) Products(ctx context.Context, admin bool, category int64, p Page) ([]Product, error) {
	if category < 0 || !validPage(p) {
		return nil, ErrInvalid
	}
	return s.repo.Products(ctx, admin, category, p)
}
func (s *Service) Product(ctx context.Context, admin bool, id int64) (Product, error) {
	return s.repo.Product(ctx, admin, id)
}
func (s *Service) Category(ctx context.Context, admin bool, id int64) (Category, error) {
	return s.repo.Category(ctx, admin, id)
}
func (s *Service) SaveCategory(ctx context.Context, actor Actor, id int64, in CategoryInput) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !validName(in.Name) || in.SortOrder < 0 || in.SortOrder > 1_000_000 {
		return 0, ErrInvalid
	}
	return s.repo.SaveCategory(ctx, actor, id, in)
}
func (s *Service) SaveProduct(ctx context.Context, actor Actor, id int64, in ProductInput) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !validName(in.Name) || in.CategoryID < 1 || !validPrice(in.Price) ||
		utf8.RuneCountInString(in.Description) > 2000 || len(in.Options) > 12 {
		return 0, ErrInvalid
	}
	for i := range in.Options {
		opt := &in.Options[i]
		opt.Name = strings.TrimSpace(opt.Name)
		if !validName(opt.Name) || opt.Min < 0 || opt.Max < 1 || opt.Min > opt.Max ||
			opt.Max > len(opt.Values) || len(opt.Values) > 24 {
			return 0, ErrInvalid
		}
		for j := range opt.Values {
			value := &opt.Values[j]
			value.Name = strings.TrimSpace(value.Name)
			if !validName(value.Name) || !validPrice(value.Delta) {
				return 0, ErrInvalid
			}
		}
	}
	return s.repo.SaveProduct(ctx, actor, id, in)
}
func (s *Service) DeleteCategory(ctx context.Context, a Actor, id int64) error {
	return s.repo.DeleteCategory(ctx, a, id)
}
func (s *Service) DeleteProduct(ctx context.Context, a Actor, id int64) error {
	return s.repo.DeleteProduct(ctx, a, id)
}

func validName(s string) bool { return s != "" && utf8.RuneCountInString(s) <= 100 }
func validPrice(v int64) bool { return v >= 0 && v <= 1_000_000_000 }
func validPage(p Page) bool {
	return p.Limit >= 1 && p.Limit <= 100 && p.Offset >= 0 && p.Offset <= 10_000
}

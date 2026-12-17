package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type FieldErrors map[string]string

func (FieldErrors) Error() string { return ErrInvalid.Error() }
func (FieldErrors) Unwrap() error { return ErrInvalid }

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
	fields := FieldErrors{}
	if !validName(in.Name) {
		fields["name"] = "Enter a category name between 1 and 100 characters."
	}
	if in.SortOrder < 0 || in.SortOrder > 1_000_000 {
		fields["sort_order"] = "Enter a whole number from 0 to 1000000."
	}
	if len(fields) > 0 {
		return 0, fields
	}
	return s.repo.SaveCategory(ctx, actor, id, in)
}
func (s *Service) SaveProduct(ctx context.Context, actor Actor, id int64, in ProductInput) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	fields := FieldErrors{}
	if !validName(in.Name) {
		fields["name"] = "Enter a product name between 1 and 100 characters."
	}
	if in.CategoryID < 1 {
		fields["category_id"] = "Enter the numeric ID of an existing category."
	}
	if !validPrice(in.Price) {
		fields["base_price_paise"] = "Enter an integer price from 0 to 1000000000 paise. For example, 6500 means 65 rupees."
	}
	if utf8.RuneCountInString(in.Description) > 2000 {
		fields["description"] = "Use at most 2000 characters."
	}
	if len(in.Options) > 12 {
		fields["options"] = "Send at most 12 option groups."
	}
	if len(fields) > 0 {
		return 0, fields
	}
	for i := range in.Options {
		opt := &in.Options[i]
		opt.Name = strings.TrimSpace(opt.Name)
		path := fmt.Sprintf("options[%d]", i)
		if !validName(opt.Name) {
			fields[path+".name"] = "Enter a name between 1 and 100 characters."
		}
		if opt.Min < 0 || opt.Max < 1 || opt.Min > opt.Max ||
			opt.Max > len(opt.Values) || len(opt.Values) > 24 {
			fields[path] = "Send up to 24 values. min_select must be at least 0 and no greater than max_select. max_select must be at least 1 and no greater than the number of values."
		}
		for j := range opt.Values {
			value := &opt.Values[j]
			value.Name = strings.TrimSpace(value.Name)
			if !validName(value.Name) {
				fields[fmt.Sprintf("%s.values[%d].name", path, j)] = "Enter a name between 1 and 100 characters."
			}
			if !validPrice(value.Delta) {
				fields[fmt.Sprintf("%s.values[%d].price_delta_paise", path, j)] = "Enter an integer price adjustment from 0 to 1000000000 paise."
			}
		}
	}
	if len(fields) > 0 {
		return 0, fields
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

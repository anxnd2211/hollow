// Package inventory tracks stock levels and reservations.
package inventory

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is returned (wrapped) for unknown SKUs.
	ErrNotFound = errors.New("inventory: item not found")
	// ErrInsufficient is returned (wrapped) when stock is too low.
	ErrInsufficient = errors.New("inventory: insufficient stock")
)

// Item is a stock-keeping unit and the quantity on hand.
type Item struct {
	SKU string
	Qty int
}

// Store is an in-memory stock table.
type Store struct {
	items map[string]Item
}

// NewStore returns a store holding the given items.
func NewStore(items ...Item) *Store {
	s := &Store{items: make(map[string]Item, len(items))}
	for _, it := range items {
		s.items[it.SKU] = it
	}
	return s
}

// Reserve takes qty units of sku out of stock and returns the updated item.
// Errors wrap ErrNotFound for unknown SKUs and ErrInsufficient when stock is
// too low, so callers can use errors.Is.
func (s *Store) Reserve(sku string, qty int) (Item, error) {
	if qty <= 0 {
		return Item{}, fmt.Errorf("inventory: reserve %d of %s: quantity must be positive", qty, sku)
	}
	it, ok := s.items[sku]
	if !ok {
		return Item{}, fmt.Errorf("inventory: reserve %s: %w", sku, ErrNotFound)
	}
	if it.Qty < qty {
		return Item{}, fmt.Errorf("inventory: reserve %d of %s: %w (have %d)", qty, sku, ErrInsufficient, it.Qty)
	}
	it.Qty -= qty
	s.items[sku] = it
	return it, nil
}

package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"mochi-house/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var BoxBasePrices = map[int]float64{
	4:  14.0,
	6:  20.0,
	9:  28.5,
	12: 36.0,
}

var ValidOrderStatuses = map[string]bool{
	"pending":   true,
	"preparing": true,
	"shipped":   true,
	"delivered": true,
	"cancelled": true,
}

type GiftBoxItemInput struct {
	FlavorID uint `json:"flavor_id" binding:"required"`
	Quantity int  `json:"quantity" binding:"required,min=1"`
}

type OrderItemInput struct {
	ProductID *uint   `json:"product_id"`
	GiftBoxID *uint   `json:"gift_box_id"`
	ItemName  string  `json:"item_name" binding:"required"`
	Quantity  int     `json:"quantity" binding:"required,min=1"`
	UnitPrice float64 `json:"unit_price" binding:"required,gt=0"`
}

type CreateOrderInput struct {
	UserID          uint
	ShippingName    string
	ShippingAddress string
	ShippingPhone   string
	PaymentMethod   string
	PromoCode       string
	Items           []OrderItemInput
}

type OrderService struct {
	DB *gorm.DB
}

// CreateGiftBox validates flavor availability and box size, then persists a customized gift box.
func (s *OrderService) CreateGiftBox(userID *uint, boxSize int, giftMessage string, items []GiftBoxItemInput) (*models.GiftBox, error) {
	basePrice, ok := BoxBasePrices[boxSize]
	if !ok {
		return nil, errors.New("box_size must be 4, 6, 9, or 12")
	}

	totalQty := 0
	extraPrice := 0.0
	var boxItems []models.GiftBoxItem

	for _, item := range items {
		var flavor models.Flavor
		if err := s.DB.First(&flavor, item.FlavorID).Error; err != nil {
			return nil, fmt.Errorf("flavor %d not found", item.FlavorID)
		}
		if !flavor.IsAvailable {
			return nil, fmt.Errorf("flavor %q is currently unavailable", flavor.Name)
		}
		totalQty += item.Quantity
		extraPrice += float64(item.Quantity) * flavor.PriceAdjustment
		boxItems = append(boxItems, models.GiftBoxItem{
			FlavorID: item.FlavorID,
			Quantity: item.Quantity,
		})
	}

	if totalQty != boxSize {
		return nil, fmt.Errorf("selected %d mochi, expected %d", totalQty, boxSize)
	}

	box := &models.GiftBox{
		UserID:      userID,
		BoxSize:     boxSize,
		GiftMessage: giftMessage,
		TotalPrice:  basePrice + extraPrice,
		Items:       boxItems,
	}

	if err := s.DB.Create(box).Error; err != nil {
		return nil, fmt.Errorf("failed to save gift box: %w", err)
	}

	return box, nil
}

// ValidatePromoCode checks if a promo code exists, is active, and is not expired.
func (s *OrderService) ValidatePromoCode(code string) (*models.Promotion, error) {
	normalized := strings.TrimSpace(strings.ToUpper(code))
	if normalized == "" {
		return nil, errors.New("promo code is empty")
	}

	var promo models.Promotion
	if err := s.DB.Where("code = ? AND is_active = ?", normalized, true).First(&promo).Error; err != nil {
		return nil, errors.New("invalid or inactive promo code")
	}
	if promo.ExpiresAt != nil && promo.ExpiresAt.Before(time.Now()) {
		return nil, errors.New("promo code has expired")
	}
	return &promo, nil
}

// CreateOrder creates an order, decrements product stock atomically, applies active promo codes, and records payment.
func (s *OrderService) CreateOrder(input CreateOrderInput) (*models.Order, error) {
	var createdOrder models.Order

	err := s.DB.Transaction(func(tx *gorm.DB) error {
		subtotal := 0.0
		var orderItems []models.OrderItem

		for _, it := range input.Items {
			if it.ProductID != nil {
				var product models.Product
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, *it.ProductID).Error; err != nil {
					return fmt.Errorf("product %d not found", *it.ProductID)
				}
				if product.Stock < it.Quantity {
					return fmt.Errorf("insufficient stock for %s (available: %d)", product.Name, product.Stock)
				}
				product.Stock -= it.Quantity
				if err := tx.Save(&product).Error; err != nil {
					return err
				}
			}

			subtotal += it.UnitPrice * float64(it.Quantity)
			orderItems = append(orderItems, models.OrderItem{
				ProductID: it.ProductID,
				GiftBoxID: it.GiftBoxID,
				ItemName:  it.ItemName,
				Quantity:  it.Quantity,
				UnitPrice: it.UnitPrice,
			})
		}

		discount := 0.0
		normalizedPromo := strings.TrimSpace(strings.ToUpper(input.PromoCode))
		if normalizedPromo != "" {
			var promo models.Promotion
			if err := tx.Where("code = ? AND is_active = ?", normalizedPromo, true).First(&promo).Error; err != nil {
				return errors.New("invalid or inactive promo code")
			}
			if promo.ExpiresAt != nil && promo.ExpiresAt.Before(time.Now()) {
				return errors.New("promo code has expired")
			}
			discount = subtotal * (float64(promo.DiscountPercent) / 100.0)
		}

		total := subtotal - discount
		if total < 0 {
			total = 0
		}

		method := strings.ToLower(strings.TrimSpace(input.PaymentMethod))
		if method == "" {
			method = "card"
		}
		paymentStatus := "paid"
		if method == "chapa" {
			paymentStatus = "pending"
		}

		now := time.Now()
		createdOrder = models.Order{
			UserID:          input.UserID,
			OrderNumber:     fmt.Sprintf("MH-%d-%06d", now.Year(), now.UnixNano()%1000000),
			Status:          "pending",
			Subtotal:        subtotal,
			DiscountAmount:  discount,
			TotalAmount:     total,
			ShippingName:    input.ShippingName,
			ShippingAddress: input.ShippingAddress,
			ShippingPhone:   input.ShippingPhone,
			PromoCode:       normalizedPromo,
			Items:           orderItems,
			Payment: &models.Payment{
				Method:         method,
				Status:         paymentStatus,
				Amount:         total,
				TransactionRef: fmt.Sprintf("TXN-%d", now.UnixNano()),
				PaidAt:         now,
			},
		}

		if err := tx.Create(&createdOrder).Error; err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return &createdOrder, nil
}

// UpdateOrderStatus updates an order's status and restores product stock when transitioning to cancelled.
func (s *OrderService) UpdateOrderStatus(orderID string, newStatus string) (*models.Order, error) {
	normalized := strings.TrimSpace(strings.ToLower(newStatus))
	if !ValidOrderStatuses[normalized] {
		return nil, fmt.Errorf("invalid status %q: allowed pending, preparing, shipped, delivered, cancelled", newStatus)
	}

	var order models.Order
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Preload("Items").First(&order, orderID).Error; err != nil {
			return err
		}

		previousStatus := order.Status
		if previousStatus != "cancelled" && normalized == "cancelled" {
			for _, item := range order.Items {
				if item.ProductID != nil {
					if err := tx.Model(&models.Product{}).
						Where("id = ?", *item.ProductID).
						UpdateColumn("stock", gorm.Expr("stock + ?", item.Quantity)).Error; err != nil {
						return err
					}
				}
			}
		}

		order.Status = normalized
		return tx.Save(&order).Error
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}

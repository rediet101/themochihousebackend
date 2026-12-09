package models

import "time"

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	FullName     string    `gorm:"size:120;not null" json:"full_name"`
	Email        string    `gorm:"size:160;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"not null" json:"-"`
	Role         string    `gorm:"size:20;default:customer;not null" json:"role"`
	Phone        string    `gorm:"size:40" json:"phone"`
	Address      string    `json:"address"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Category struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Slug        string    `gorm:"size:100;uniqueIndex;not null" json:"slug"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Product struct {
	ID           uint           `gorm:"primaryKey" json:"id"`
	CategoryID   uint           `gorm:"not null" json:"category_id"`
	Category     Category       `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Name         string         `gorm:"size:160;not null" json:"name"`
	Slug         string         `gorm:"size:160;uniqueIndex;not null" json:"slug"`
	Description  string         `gorm:"not null" json:"description"`
	Ingredients  string         `json:"ingredients"`
	Allergens    string         `json:"allergens"`
	Price           float64        `gorm:"type:numeric(10,2);not null" json:"price"`
	DiscountPercent int            `gorm:"-" json:"discount_percent,omitempty"`
	DiscountedPrice *float64       `gorm:"-" json:"discounted_price,omitempty"`
	Stock           int            `gorm:"default:0;not null" json:"stock"`
	IsFeatured   bool           `gorm:"default:false;not null" json:"is_featured"`
	IsBestseller bool           `gorm:"default:false;not null" json:"is_bestseller"`
	IsSeasonal   bool           `gorm:"default:false;not null" json:"is_seasonal"`
	Images       []ProductImage `gorm:"foreignKey:ProductID" json:"images,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type ProductImage struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	ProductID uint   `gorm:"not null" json:"product_id"`
	ImageURL  string `gorm:"not null" json:"image_url"`
	IsPrimary bool   `gorm:"default:false;not null" json:"is_primary"`
}

type Flavor struct {
	ID              uint    `gorm:"primaryKey" json:"id"`
	Name            string  `gorm:"size:100;not null" json:"name"`
	JapaneseName    string  `gorm:"size:100" json:"japanese_name"`
	Description     string  `json:"description"`
	ColorHex        string  `gorm:"size:16" json:"color_hex"`
	PriceAdjustment float64 `gorm:"type:numeric(10,2);default:0;not null" json:"price_adjustment"`
	IsAvailable     bool    `gorm:"default:true;not null" json:"is_available"`
}

type GiftBox struct {
	ID          uint          `gorm:"primaryKey" json:"id"`
	UserID      *uint         `json:"user_id,omitempty"`
	BoxSize     int           `gorm:"not null" json:"box_size"`
	GiftMessage string        `json:"gift_message"`
	TotalPrice  float64       `gorm:"type:numeric(10,2);not null" json:"total_price"`
	Items       []GiftBoxItem `gorm:"foreignKey:GiftBoxID" json:"items"`
	CreatedAt   time.Time     `json:"created_at"`
}

type GiftBoxItem struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	GiftBoxID uint   `gorm:"not null" json:"gift_box_id"`
	FlavorID  uint   `gorm:"not null" json:"flavor_id"`
	Flavor    Flavor `gorm:"foreignKey:FlavorID" json:"flavor,omitempty"`
	Quantity  int    `gorm:"not null" json:"quantity"`
}

type Cart struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	UserID    uint       `gorm:"uniqueIndex;not null" json:"user_id"`
	Items     []CartItem `gorm:"foreignKey:CartID" json:"items"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type CartItem struct {
	ID        uint     `gorm:"primaryKey" json:"id"`
	CartID    uint     `gorm:"not null" json:"cart_id"`
	ProductID *uint    `json:"product_id,omitempty"`
	Product   *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	GiftBoxID *uint    `json:"gift_box_id,omitempty"`
	GiftBox   *GiftBox `gorm:"foreignKey:GiftBoxID" json:"gift_box,omitempty"`
	Quantity  int      `gorm:"not null" json:"quantity"`
}

type Promotion struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	Code            string     `gorm:"size:40;uniqueIndex;not null" json:"code"`
	Description     string     `json:"description"`
	DiscountPercent int        `gorm:"not null" json:"discount_percent"`
	IsActive        bool       `gorm:"default:true;not null" json:"is_active"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
}

type Order struct {
	ID              uint        `gorm:"primaryKey" json:"id"`
	UserID          uint        `gorm:"not null" json:"user_id"`
	User            *User       `gorm:"foreignKey:UserID" json:"user,omitempty"`
	OrderNumber     string      `gorm:"size:40;uniqueIndex;not null" json:"order_number"`
	Status          string      `gorm:"size:30;default:pending;not null" json:"status"`
	Subtotal        float64     `gorm:"type:numeric(10,2);not null" json:"subtotal"`
	DiscountAmount  float64     `gorm:"type:numeric(10,2);default:0;not null" json:"discount_amount"`
	TotalAmount     float64     `gorm:"type:numeric(10,2);not null" json:"total_amount"`
	ShippingName    string      `gorm:"size:120;not null" json:"shipping_name"`
	ShippingAddress string      `gorm:"not null" json:"shipping_address"`
	ShippingPhone   string      `gorm:"size:40;not null" json:"shipping_phone"`
	PromoCode       string      `gorm:"size:40" json:"promo_code"`
	Items           []OrderItem `gorm:"foreignKey:OrderID" json:"items"`
	Payment         *Payment    `gorm:"foreignKey:OrderID" json:"payment,omitempty"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

type OrderItem struct {
	ID        uint    `gorm:"primaryKey" json:"id"`
	OrderID   uint    `gorm:"not null" json:"order_id"`
	ProductID *uint   `json:"product_id,omitempty"`
	GiftBoxID *uint   `json:"gift_box_id,omitempty"`
	ItemName  string  `gorm:"size:160;not null" json:"item_name"`
	Quantity  int     `gorm:"not null" json:"quantity"`
	UnitPrice float64 `gorm:"type:numeric(10,2);not null" json:"unit_price"`
}

type Payment struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	OrderID        uint      `gorm:"uniqueIndex;not null" json:"order_id"`
	Method         string    `gorm:"size:40;not null" json:"method"`
	Status         string    `gorm:"size:30;default:paid;not null" json:"status"`
	Amount         float64   `gorm:"type:numeric(10,2);not null" json:"amount"`
	TransactionRef string    `gorm:"size:120" json:"transaction_ref"`
	PaidAt         time.Time `json:"paid_at"`
}

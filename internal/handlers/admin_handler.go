package handlers

import (
	"net/http"
	"strings"
	"time"

	"mochi-house/internal/models"
	"mochi-house/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AdminHandler struct {
	DB           *gorm.DB
	OrderService *services.OrderService
}

type customerSummary struct {
	ID         uint      `json:"id"`
	FullName   string    `json:"full_name"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	Phone      string    `json:"phone"`
	Address    string    `json:"address"`
	OrderCount int64     `json:"order_count"`
	TotalSpent float64   `json:"total_spent"`
	CreatedAt  time.Time `json:"created_at"`
}

func (h *AdminHandler) ListCustomers(c *gin.Context) {
	var users []models.User
	query := h.DB.Order("created_at DESC")
	if c.Query("role") != "all" {
		query = query.Where("role = ?", "customer")
	}
	if search := strings.TrimSpace(c.Query("q")); search != "" {
		like := "%" + search + "%"
		query = query.Where("full_name ILIKE ? OR email ILIKE ?", like, like)
	}
	if err := query.Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load customers"})
		return
	}

	type orderAgg struct {
		UserID     uint
		OrderCount int64
		TotalSpent float64
	}
	var aggs []orderAgg
	h.DB.Model(&models.Order{}).
		Select("user_id, COUNT(*) AS order_count, COALESCE(SUM(CASE WHEN status <> 'cancelled' THEN total_amount ELSE 0 END), 0) AS total_spent").
		Group("user_id").
		Scan(&aggs)

	aggMap := make(map[uint]orderAgg, len(aggs))
	for _, a := range aggs {
		aggMap[a.UserID] = a
	}

	result := make([]customerSummary, 0, len(users))
	for _, u := range users {
		agg := aggMap[u.ID]
		result = append(result, customerSummary{
			ID:         u.ID,
			FullName:   u.FullName,
			Email:      u.Email,
			Role:       u.Role,
			Phone:      u.Phone,
			Address:    u.Address,
			OrderCount: agg.OrderCount,
			TotalSpent: agg.TotalSpent,
			CreatedAt:  u.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"customers": result})
}

func (h *AdminHandler) GetCustomer(c *gin.Context) {
	var user models.User
	if err := h.DB.First(&user, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}

	var orders []models.Order
	h.DB.Preload("Items").Preload("Payment").
		Where("user_id = ?", user.ID).
		Order("created_at DESC").
		Find(&orders)

	var totalSpent float64
	for _, o := range orders {
		if o.Status != "cancelled" {
			totalSpent += o.TotalAmount
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"customer":    user,
		"orders":      orders,
		"order_count": len(orders),
		"total_spent": totalSpent,
	})
}

func (h *AdminHandler) GetCustomerOrders(c *gin.Context) {
	var user models.User
	if err := h.DB.First(&user, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "customer not found"})
		return
	}

	var orders []models.Order
	if err := h.DB.Preload("Items").Preload("Payment").
		Where("user_id = ?", user.ID).
		Order("created_at DESC").
		Find(&orders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load customer orders"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

// --- Promotions & Discount Codes ---

func (h *AdminHandler) ListPromotions(c *gin.Context) {
	var promos []models.Promotion
	if err := h.DB.Order("id DESC").Find(&promos).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load promotions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"promotions": promos})
}

type promotionPayload struct {
	Code            string     `json:"code" binding:"required"`
	Description     string     `json:"description"`
	DiscountPercent int        `json:"discount_percent" binding:"required,min=1,max=100"`
	IsActive        *bool      `json:"is_active"`
	ExpiresAt       *time.Time `json:"expires_at"`
}

func (h *AdminHandler) CreatePromotion(c *gin.Context) {
	var req promotionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	promo := models.Promotion{
		Code:            strings.TrimSpace(strings.ToUpper(req.Code)),
		Description:     req.Description,
		DiscountPercent: req.DiscountPercent,
		IsActive:        isActive,
		ExpiresAt:       req.ExpiresAt,
	}

	if err := h.DB.Create(&promo).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "failed to create promotion (code may already exist)"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"promotion": promo})
}

func (h *AdminHandler) UpdatePromotion(c *gin.Context) {
	var promo models.Promotion
	if err := h.DB.First(&promo, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "promotion not found"})
		return
	}

	var req struct {
		Code            *string    `json:"code"`
		Description     *string    `json:"description"`
		DiscountPercent *int       `json:"discount_percent"`
		IsActive        *bool      `json:"is_active"`
		ExpiresAt       *time.Time `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Code != nil && strings.TrimSpace(*req.Code) != "" {
		promo.Code = strings.TrimSpace(strings.ToUpper(*req.Code))
	}
	if req.Description != nil {
		promo.Description = *req.Description
	}
	if req.DiscountPercent != nil {
		if *req.DiscountPercent < 1 || *req.DiscountPercent > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "discount_percent must be between 1 and 100"})
			return
		}
		promo.DiscountPercent = *req.DiscountPercent
	}
	if req.IsActive != nil {
		promo.IsActive = *req.IsActive
	}
	if req.ExpiresAt != nil {
		promo.ExpiresAt = req.ExpiresAt
	}

	if err := h.DB.Save(&promo).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update promotion"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"promotion": promo})
}

func (h *AdminHandler) DeletePromotion(c *gin.Context) {
	result := h.DB.Delete(&models.Promotion{}, c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete promotion"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "promotion not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *AdminHandler) ValidatePromotion(c *gin.Context) {
	code := c.Query("code")
	promo, err := h.OrderService.ValidatePromoCode(code)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"valid": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"valid": true, "promotion": promo})
}

func (h *AdminHandler) ListActivePromotions(c *gin.Context) {
	var promos []models.Promotion
	now := time.Now()
	if err := h.DB.Where("is_active = ? AND (expires_at IS NULL OR expires_at > ?)", true, now).
		Order("discount_percent DESC").
		Find(&promos).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load promotions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"promotions": promos})
}

func (h *AdminHandler) ApplyPromotion(c *gin.Context) {
	var body struct {
		Code     string  `json:"code" binding:"required"`
		Subtotal float64 `json:"subtotal"`
		Items    []struct {
			UnitPrice float64 `json:"unit_price"`
			Quantity  int     `json:"quantity"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	promo, err := h.OrderService.ValidatePromoCode(body.Code)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"valid": false, "error": err.Error()})
		return
	}

	subtotal := body.Subtotal
	if subtotal <= 0 && len(body.Items) > 0 {
		for _, it := range body.Items {
			subtotal += it.UnitPrice * float64(it.Quantity)
		}
	}

	discountAmount := subtotal * (float64(promo.DiscountPercent) / 100.0)
	totalAmount := subtotal - discountAmount
	if totalAmount < 0 {
		totalAmount = 0
	}

	c.JSON(http.StatusOK, gin.H{
		"valid":            true,
		"promotion":        promo,
		"discount_percent": promo.DiscountPercent,
		"subtotal":         subtotal,
		"discount_amount":  discountAmount,
		"total_amount":     totalAmount,
	})
}

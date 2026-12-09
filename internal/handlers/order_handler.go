package handlers

import (
	"errors"
	"net/http"

	"mochi-house/internal/models"
	"mochi-house/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OrderHandler struct {
	DB           *gorm.DB
	OrderService *services.OrderService
}

type createGiftBoxRequest struct {
	BoxSize     int                         `json:"box_size" binding:"required"`
	GiftMessage string                      `json:"gift_message"`
	Items       []services.GiftBoxItemInput `json:"items" binding:"required,min=1"`
}

func (h *OrderHandler) CreateGiftBox(c *gin.Context) {
	var req createGiftBoxRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var userIDPtr *uint
	if uid, exists := c.Get("userID"); exists {
		if id, ok := uid.(uint); ok {
			userIDPtr = &id
		}
	}

	box, err := h.OrderService.CreateGiftBox(userIDPtr, req.BoxSize, req.GiftMessage, req.Items)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"gift_box": box})
}

type createOrderRequest struct {
	ShippingName    string                    `json:"shipping_name" binding:"required"`
	ShippingAddress string                    `json:"shipping_address" binding:"required"`
	ShippingPhone   string                    `json:"shipping_phone" binding:"required"`
	PaymentMethod   string                    `json:"payment_method"`
	PromoCode       string                    `json:"promo_code"`
	Items           []services.OrderItemInput `json:"items" binding:"required,min=1"`
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, _ := c.Get("userID")
	uid, _ := userID.(uint)

	order, err := h.OrderService.CreateOrder(services.CreateOrderInput{
		UserID:          uid,
		ShippingName:    req.ShippingName,
		ShippingAddress: req.ShippingAddress,
		ShippingPhone:   req.ShippingPhone,
		PaymentMethod:   req.PaymentMethod,
		PromoCode:       req.PromoCode,
		Items:           req.Items,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"order": order})
}

func (h *OrderHandler) GetMyOrders(c *gin.Context) {
	userID, _ := c.Get("userID")
	var orders []models.Order
	if err := h.DB.Preload("Items").Preload("Payment").
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&orders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load orders"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (h *OrderHandler) AdminGetOrders(c *gin.Context) {
	var orders []models.Order
	query := h.DB.Preload("Items").Preload("User").Preload("Payment").Order("created_at DESC")
	if status := c.Query("status"); status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if err := query.Find(&orders).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load orders"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (h *OrderHandler) AdminGetOrder(c *gin.Context) {
	var order models.Order
	if err := h.DB.Preload("Items").Preload("User").Preload("Payment").First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": order})
}

func (h *OrderHandler) AdminUpdateOrderStatus(c *gin.Context) {
	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	order, err := h.OrderService.UpdateOrderStatus(c.Param("id"), body.Status)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	h.DB.Preload("Items").Preload("User").Preload("Payment").First(order, order.ID)
	c.JSON(http.StatusOK, gin.H{"order": order})
}

func (h *OrderHandler) AdminAnalytics(c *gin.Context) {
	var totalOrders int64
	var totalRevenue float64
	var totalProducts int64
	var totalCustomers int64
	var lowStockProducts int64

	h.DB.Model(&models.Order{}).Count(&totalOrders)
	h.DB.Model(&models.Order{}).
		Where("status <> ?", "cancelled").
		Select("COALESCE(SUM(total_amount), 0)").
		Scan(&totalRevenue)
	h.DB.Model(&models.Product{}).Count(&totalProducts)
	h.DB.Model(&models.User{}).Where("role = ?", "customer").Count(&totalCustomers)
	h.DB.Model(&models.Product{}).Where("stock <= ?", 10).Count(&lowStockProducts)

	type statusRow struct {
		Status string
		Count  int64
	}
	var statusRows []statusRow
	h.DB.Model(&models.Order{}).Select("status, COUNT(*) AS count").Group("status").Scan(&statusRows)

	ordersByStatus := map[string]int64{
		"pending":   0,
		"preparing": 0,
		"shipped":   0,
		"delivered": 0,
		"cancelled": 0,
	}
	for _, r := range statusRows {
		ordersByStatus[r.Status] = r.Count
	}

	var recentOrders []models.Order
	h.DB.Preload("User").Order("created_at DESC").Limit(5).Find(&recentOrders)

	type topProduct struct {
		ItemName     string  `json:"item_name"`
		TotalSold    int64   `json:"total_sold"`
		TotalRevenue float64 `json:"total_revenue"`
	}
	var topProducts []topProduct
	h.DB.Model(&models.OrderItem{}).
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("orders.status <> ?", "cancelled").
		Select("order_items.item_name, SUM(order_items.quantity) AS total_sold, SUM(order_items.quantity * order_items.unit_price) AS total_revenue").
		Group("order_items.item_name").
		Order("total_sold DESC").
		Limit(5).
		Scan(&topProducts)

	c.JSON(http.StatusOK, gin.H{
		"total_orders":       totalOrders,
		"total_revenue":      totalRevenue,
		"total_products":     totalProducts,
		"total_customers":    totalCustomers,
		"low_stock_products": lowStockProducts,
		"orders_by_status":   ordersByStatus,
		"recent_orders":      recentOrders,
		"top_products":       topProducts,
	})
}

package handlers

import (
	"net/http"

	"mochi-house/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CartHandler struct {
	DB *gorm.DB
}

func (h *CartHandler) getOrCreateCart(userID uint) (*models.Cart, error) {
	var cart models.Cart
	err := h.DB.Where("user_id = ?", userID).First(&cart).Error
	if err == nil {
		return &cart, nil
	}
	if err != gorm.ErrRecordNotFound {
		return nil, err
	}
	cart = models.Cart{UserID: userID}
	if err := h.DB.Create(&cart).Error; err != nil {
		return nil, err
	}
	return &cart, nil
}

func (h *CartHandler) loadCartResponse(cartID uint) (*models.Cart, error) {
	var cart models.Cart
	err := h.DB.Preload("Items.Product.Images").Preload("Items.GiftBox.Items.Flavor").First(&cart, cartID).Error
	if err != nil {
		return nil, err
	}
	return &cart, nil
}

func (h *CartHandler) GetCart(c *gin.Context) {
	uid, _ := c.Get("userID")
	userID, _ := uid.(uint)

	cart, err := h.getOrCreateCart(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load cart"})
		return
	}

	loaded, err := h.loadCartResponse(cart.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load cart items"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"cart": loaded})
}

func (h *CartHandler) AddCartItem(c *gin.Context) {
	var body struct {
		ProductID *uint `json:"product_id"`
		GiftBoxID *uint `json:"gift_box_id"`
		Quantity  int   `json:"quantity" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if (body.ProductID == nil && body.GiftBoxID == nil) || (body.ProductID != nil && body.GiftBoxID != nil) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provide either product_id or gift_box_id"})
		return
	}

	uid, _ := c.Get("userID")
	userID, _ := uid.(uint)

	cart, err := h.getOrCreateCart(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to access cart"})
		return
	}

	var existing models.CartItem
	query := h.DB.Where("cart_id = ?", cart.ID)
	if body.ProductID != nil {
		query = query.Where("product_id = ?", *body.ProductID)
	} else {
		query = query.Where("gift_box_id = ?", *body.GiftBoxID)
	}

	if err := query.First(&existing).Error; err == nil {
		existing.Quantity += body.Quantity
		h.DB.Save(&existing)
	} else {
		item := models.CartItem{
			CartID:    cart.ID,
			ProductID: body.ProductID,
			GiftBoxID: body.GiftBoxID,
			Quantity:  body.Quantity,
		}
		if err := h.DB.Create(&item).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to add item to cart"})
			return
		}
	}

	loaded, _ := h.loadCartResponse(cart.ID)
	c.JSON(http.StatusOK, gin.H{"cart": loaded})
}

func (h *CartHandler) UpdateCartItem(c *gin.Context) {
	var body struct {
		Quantity int `json:"quantity" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	uid, _ := c.Get("userID")
	userID, _ := uid.(uint)

	cart, err := h.getOrCreateCart(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to access cart"})
		return
	}

	var item models.CartItem
	if err := h.DB.Where("id = ? AND cart_id = ?", c.Param("id"), cart.ID).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "cart item not found"})
		return
	}
	item.Quantity = body.Quantity
	h.DB.Save(&item)

	loaded, _ := h.loadCartResponse(cart.ID)
	c.JSON(http.StatusOK, gin.H{"cart": loaded})
}

func (h *CartHandler) RemoveCartItem(c *gin.Context) {
	uid, _ := c.Get("userID")
	userID, _ := uid.(uint)

	cart, err := h.getOrCreateCart(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to access cart"})
		return
	}

	result := h.DB.Where("id = ? AND cart_id = ?", c.Param("id"), cart.ID).Delete(&models.CartItem{})
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "cart item not found"})
		return
	}

	loaded, _ := h.loadCartResponse(cart.ID)
	c.JSON(http.StatusOK, gin.H{"cart": loaded})
}

func (h *CartHandler) ClearCart(c *gin.Context) {
	uid, _ := c.Get("userID")
	userID, _ := uid.(uint)

	cart, err := h.getOrCreateCart(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to access cart"})
		return
	}

	h.DB.Where("cart_id = ?", cart.ID).Delete(&models.CartItem{})
	loaded, _ := h.loadCartResponse(cart.ID)
	c.JSON(http.StatusOK, gin.H{"cart": loaded})
}

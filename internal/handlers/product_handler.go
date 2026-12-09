package handlers

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mochi-house/internal/models"
	"mochi-house/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ProductHandler struct {
	DB           *gorm.DB
	ImageService *services.ImageService
}

func slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, " ", "-")
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-")
}

func (h *ProductHandler) findActivePromo(code string) *models.Promotion {
	normalized := strings.TrimSpace(strings.ToUpper(code))
	if normalized == "" {
		return nil
	}
	var promo models.Promotion
	if err := h.DB.Where("code = ? AND is_active = ?", normalized, true).First(&promo).Error; err != nil {
		return nil
	}
	if promo.ExpiresAt != nil && promo.ExpiresAt.Before(time.Now()) {
		return nil
	}
	return &promo
}

func applyPromoToProduct(p *models.Product, promo *models.Promotion) {
	if promo == nil {
		return
	}
	discounted := math.Round(p.Price*(1.0-float64(promo.DiscountPercent)/100.0)*100) / 100
	p.DiscountPercent = promo.DiscountPercent
	p.DiscountedPrice = &discounted
}

func (h *ProductHandler) ListProducts(c *gin.Context) {
	var products []models.Product
	query := h.DB.Preload("Category").Preload("Images")

	if catSlug := c.Query("category"); catSlug != "" && catSlug != "all" {
		query = query.Joins("JOIN categories ON categories.id = products.category_id").
			Where("categories.slug = ?", catSlug)
	}

	if search := c.Query("q"); search != "" {
		like := "%" + search + "%"
		query = query.Where("products.name ILIKE ? OR products.description ILIKE ?", like, like)
	}

	if err := query.Order("products.id ASC").Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load products"})
		return
	}

	promo := h.findActivePromo(c.Query("promo_code"))
	if promo != nil {
		for i := range products {
			applyPromoToProduct(&products[i], promo)
		}
		c.JSON(http.StatusOK, gin.H{"products": products, "promotion": promo})
		return
	}
	c.JSON(http.StatusOK, gin.H{"products": products})
}

func (h *ProductHandler) GetProduct(c *gin.Context) {
	var product models.Product
	if err := h.DB.Preload("Category").Preload("Images").First(&product, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	promo := h.findActivePromo(c.Query("promo_code"))
	if promo != nil {
		applyPromoToProduct(&product, promo)
		c.JSON(http.StatusOK, gin.H{"product": product, "promotion": promo})
		return
	}
	c.JSON(http.StatusOK, gin.H{"product": product})
}

func (h *ProductHandler) ListCategories(c *gin.Context) {
	var categories []models.Category
	if err := h.DB.Order("id ASC").Find(&categories).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load categories"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"categories": categories})
}

func (h *ProductHandler) ListFlavors(c *gin.Context) {
	var flavors []models.Flavor
	if err := h.DB.Where("is_available = ?", true).Order("id ASC").Find(&flavors).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load flavors"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flavors": flavors})
}

type productPayload struct {
	CategoryID   uint    `json:"category_id" binding:"required"`
	Name         string  `json:"name" binding:"required"`
	Slug         string  `json:"slug"`
	Description  string  `json:"description" binding:"required"`
	Ingredients  string  `json:"ingredients"`
	Allergens    string  `json:"allergens"`
	Price        float64 `json:"price" binding:"required,gt=0"`
	Stock        int     `json:"stock" binding:"min=0"`
	IsFeatured   bool    `json:"is_featured"`
	IsBestseller bool    `json:"is_bestseller"`
	IsSeasonal   bool    `json:"is_seasonal"`
}

func (h *ProductHandler) CreateProduct(c *gin.Context) {
	var req productPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var cat models.Category
	if err := h.DB.First(&cat, req.CategoryID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "category not found"})
		return
	}

	slug := req.Slug
	if strings.TrimSpace(slug) == "" {
		slug = slugify(req.Name)
	}

	product := models.Product{
		CategoryID:   req.CategoryID,
		Name:         req.Name,
		Slug:         slug,
		Description:  req.Description,
		Ingredients:  req.Ingredients,
		Allergens:    req.Allergens,
		Price:        req.Price,
		Stock:        req.Stock,
		IsFeatured:   req.IsFeatured,
		IsBestseller: req.IsBestseller,
		IsSeasonal:   req.IsSeasonal,
	}

	if err := h.DB.Create(&product).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "failed to create product (slug may already exist)"})
		return
	}

	h.DB.Preload("Category").Preload("Images").First(&product, product.ID)
	c.JSON(http.StatusCreated, gin.H{"product": product})
}

type updateProductPayload struct {
	CategoryID   *uint    `json:"category_id"`
	Name         *string  `json:"name"`
	Slug         *string  `json:"slug"`
	Description  *string  `json:"description"`
	Ingredients  *string  `json:"ingredients"`
	Allergens    *string  `json:"allergens"`
	Price        *float64 `json:"price"`
	Stock        *int     `json:"stock"`
	IsFeatured   *bool    `json:"is_featured"`
	IsBestseller *bool    `json:"is_bestseller"`
	IsSeasonal   *bool    `json:"is_seasonal"`
}

func (h *ProductHandler) UpdateProduct(c *gin.Context) {
	var product models.Product
	if err := h.DB.First(&product, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var req updateProductPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.CategoryID != nil {
		var cat models.Category
		if err := h.DB.First(&cat, *req.CategoryID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "category not found"})
			return
		}
		product.CategoryID = *req.CategoryID
	}
	if req.Name != nil {
		product.Name = *req.Name
	}
	if req.Slug != nil && strings.TrimSpace(*req.Slug) != "" {
		product.Slug = *req.Slug
	}
	if req.Description != nil {
		product.Description = *req.Description
	}
	if req.Ingredients != nil {
		product.Ingredients = *req.Ingredients
	}
	if req.Allergens != nil {
		product.Allergens = *req.Allergens
	}
	if req.Price != nil {
		if *req.Price <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "price must be greater than 0"})
			return
		}
		product.Price = *req.Price
	}
	if req.Stock != nil {
		if *req.Stock < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "stock cannot be negative"})
			return
		}
		product.Stock = *req.Stock
	}
	if req.IsFeatured != nil {
		product.IsFeatured = *req.IsFeatured
	}
	if req.IsBestseller != nil {
		product.IsBestseller = *req.IsBestseller
	}
	if req.IsSeasonal != nil {
		product.IsSeasonal = *req.IsSeasonal
	}

	if err := h.DB.Save(&product).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update product"})
		return
	}

	h.DB.Preload("Category").Preload("Images").First(&product, product.ID)
	c.JSON(http.StatusOK, gin.H{"product": product})
}

func (h *ProductHandler) DeleteProduct(c *gin.Context) {
	result := h.DB.Delete(&models.Product{}, c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete product"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// UploadProductImage supports multipart form file upload ("image") or JSON {"image_url": "..."}.
func (h *ProductHandler) UploadProductImage(c *gin.Context) {
	var product models.Product
	if err := h.DB.First(&product, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	var imageURL string
	isPrimary := false

	contentType := c.GetHeader("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		file, err := c.FormFile("image")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "image file is required"})
			return
		}
		savedURL, err := h.ImageService.SaveProductImage(file)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		imageURL = savedURL
		isPrimary = c.PostForm("is_primary") == "true"
	} else {
		var body struct {
			ImageURL  string `json:"image_url" binding:"required"`
			IsPrimary bool   `json:"is_primary"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		imageURL = body.ImageURL
		isPrimary = body.IsPrimary
	}

	var img models.ProductImage
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if isPrimary {
			if err := tx.Model(&models.ProductImage{}).Where("product_id = ?", product.ID).Update("is_primary", false).Error; err != nil {
				return err
			}
		}
		img = models.ProductImage{
			ProductID: product.ID,
			ImageURL:  imageURL,
			IsPrimary: isPrimary,
		}
		return tx.Create(&img).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save product image"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"image": img})
}

func (h *ProductHandler) DeleteProductImage(c *gin.Context) {
	var img models.ProductImage
	if err := h.DB.Where("id = ? AND product_id = ?", c.Param("imageId"), c.Param("id")).First(&img).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product image not found"})
		return
	}

	if err := h.DB.Delete(&img).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete product image"})
		return
	}
	if h.ImageService != nil {
		h.ImageService.DeleteLocalImage(img.ImageURL)
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (h *ProductHandler) SetPrimaryProductImage(c *gin.Context) {
	var img models.ProductImage
	if err := h.DB.Where("id = ? AND product_id = ?", c.Param("imageId"), c.Param("id")).First(&img).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product image not found"})
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ProductImage{}).Where("product_id = ?", img.ProductID).Update("is_primary", false).Error; err != nil {
			return err
		}
		img.IsPrimary = true
		return tx.Save(&img).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update primary image"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"image": img})
}

// --- Admin Category Management ---

type categoryPayload struct {
	Name        string `json:"name" binding:"required"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

func (h *ProductHandler) CreateCategory(c *gin.Context) {
	var req categoryPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	slug := req.Slug
	if strings.TrimSpace(slug) == "" {
		slug = slugify(req.Name)
	}
	category := models.Category{
		Name:        req.Name,
		Slug:        slug,
		Description: req.Description,
	}
	if err := h.DB.Create(&category).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "failed to create category (slug may already exist)"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"category": category})
}

func (h *ProductHandler) UpdateCategory(c *gin.Context) {
	var category models.Category
	if err := h.DB.First(&category, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "category not found"})
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Slug        *string `json:"slug"`
		Description *string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != nil {
		category.Name = *req.Name
	}
	if req.Slug != nil && strings.TrimSpace(*req.Slug) != "" {
		category.Slug = *req.Slug
	}
	if req.Description != nil {
		category.Description = *req.Description
	}

	if err := h.DB.Save(&category).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update category"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"category": category})
}

func (h *ProductHandler) DeleteCategory(c *gin.Context) {
	var productCount int64
	h.DB.Model(&models.Product{}).Where("category_id = ?", c.Param("id")).Count(&productCount)
	if productCount > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "cannot delete category with assigned products"})
		return
	}

	result := h.DB.Delete(&models.Category{}, c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete category"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "category not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// --- Admin Flavor Management ---

func (h *ProductHandler) AdminListFlavors(c *gin.Context) {
	var flavors []models.Flavor
	if err := h.DB.Order("id ASC").Find(&flavors).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load flavors"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flavors": flavors})
}

type flavorPayload struct {
	Name            string  `json:"name" binding:"required"`
	JapaneseName    string  `json:"japanese_name"`
	Description     string  `json:"description"`
	ColorHex        string  `json:"color_hex"`
	PriceAdjustment float64 `json:"price_adjustment"`
	IsAvailable     *bool   `json:"is_available"`
}

func (h *ProductHandler) CreateFlavor(c *gin.Context) {
	var req flavorPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	isAvailable := true
	if req.IsAvailable != nil {
		isAvailable = *req.IsAvailable
	}
	flavor := models.Flavor{
		Name:            req.Name,
		JapaneseName:    req.JapaneseName,
		Description:     req.Description,
		ColorHex:        req.ColorHex,
		PriceAdjustment: req.PriceAdjustment,
		IsAvailable:     isAvailable,
	}
	if err := h.DB.Create(&flavor).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create flavor"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"flavor": flavor})
}

func (h *ProductHandler) UpdateFlavor(c *gin.Context) {
	var flavor models.Flavor
	if err := h.DB.First(&flavor, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "flavor not found"})
		return
	}

	var req struct {
		Name            *string  `json:"name"`
		JapaneseName    *string  `json:"japanese_name"`
		Description     *string  `json:"description"`
		ColorHex        *string  `json:"color_hex"`
		PriceAdjustment *float64 `json:"price_adjustment"`
		IsAvailable     *bool    `json:"is_available"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != nil {
		flavor.Name = *req.Name
	}
	if req.JapaneseName != nil {
		flavor.JapaneseName = *req.JapaneseName
	}
	if req.Description != nil {
		flavor.Description = *req.Description
	}
	if req.ColorHex != nil {
		flavor.ColorHex = *req.ColorHex
	}
	if req.PriceAdjustment != nil {
		flavor.PriceAdjustment = *req.PriceAdjustment
	}
	if req.IsAvailable != nil {
		flavor.IsAvailable = *req.IsAvailable
	}

	if err := h.DB.Save(&flavor).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update flavor"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"flavor": flavor})
}

func (h *ProductHandler) DeleteFlavor(c *gin.Context) {
	result := h.DB.Delete(&models.Flavor{}, c.Param("id"))
	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete flavor (may be referenced by gift boxes)"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "flavor not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// --- Inventory Management ---

func (h *ProductHandler) GetInventory(c *gin.Context) {
	threshold := 10
	if raw := c.Query("low_stock_threshold"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			threshold = parsed
		}
	}

	var products []models.Product
	query := h.DB.Preload("Category").Order("stock ASC, id ASC")
	if c.Query("low_stock_only") == "true" {
		query = query.Where("stock <= ?", threshold)
	}
	if c.Query("out_of_stock") == "true" {
		query = query.Where("stock = 0")
	}

	if err := query.Find(&products).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load inventory"})
		return
	}

	type inventoryItem struct {
		ID           uint   `json:"id"`
		Name         string `json:"name"`
		Slug         string `json:"slug"`
		Category     string `json:"category"`
		Stock        int    `json:"stock"`
		IsAvailable  bool   `json:"is_available"`
		IsLowStock   bool   `json:"is_low_stock"`
		Price        float64 `json:"price"`
	}

	items := make([]inventoryItem, 0, len(products))
	lowStockCount := 0
	outOfStockCount := 0
	for _, p := range products {
		if p.Stock == 0 {
			outOfStockCount++
		}
		if p.Stock <= threshold {
			lowStockCount++
		}
		items = append(items, inventoryItem{
			ID:          p.ID,
			Name:        p.Name,
			Slug:        p.Slug,
			Category:    p.Category.Name,
			Stock:       p.Stock,
			IsAvailable: p.Stock > 0,
			IsLowStock:  p.Stock <= threshold,
			Price:       p.Price,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"inventory":          items,
		"low_stock_count":    lowStockCount,
		"out_of_stock_count": outOfStockCount,
		"threshold":          threshold,
	})
}

func (h *ProductHandler) UpdateProductStock(c *gin.Context) {
	var body struct {
		Stock *int `json:"stock" binding:"required,min=0"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var product models.Product
	if err := h.DB.First(&product, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		return
	}

	product.Stock = *body.Stock
	if err := h.DB.Save(&product).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update stock"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"product":      product,
		"is_available": product.Stock > 0,
	})
}

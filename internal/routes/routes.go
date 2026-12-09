package routes

import (
	"net/http"

	"mochi-house/internal/config"
	"mochi-house/internal/handlers"
	"mochi-house/internal/middleware"
	"mochi-house/internal/services"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SetupRouter configures all REST API endpoints, static uploads, CORS, and JWT middleware.
func SetupRouter(db *gorm.DB, cfg *config.Config) *gin.Engine {
	gin.SetMode(cfg.GinMode)
	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.FrontendOrigin, "http://localhost:5173"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	// Serve uploaded product images
	r.Static("/uploads", "./uploads")

	imageService := services.NewImageService("")
	orderService := &services.OrderService{DB: db}
	chapaService := services.NewChapaService(
		cfg.ChapaPublicKey,
		cfg.ChapaSecretKey,
		cfg.ChapaBaseURL,
		cfg.ChapaCallbackURL,
		cfg.ChapaReturnURL,
	)

	authHandler := &handlers.AuthHandler{
		DB:              db,
		JWTSecret:       cfg.JWTSecret,
		JWTExpiresHours: cfg.JWTExpiresHours,
	}
	productHandler := &handlers.ProductHandler{
		DB:           db,
		ImageService: imageService,
	}
	orderHandler := &handlers.OrderHandler{
		DB:           db,
		OrderService: orderService,
	}
	adminHandler := &handlers.AdminHandler{
		DB:           db,
		OrderService: orderService,
	}
	cartHandler := &handlers.CartHandler{DB: db}
	paymentHandler := &handlers.PaymentHandler{
		DB:           db,
		ChapaService: chapaService,
	}

	v1 := r.Group("/api/v1")
	{
		v1.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "mochi-house-api"})
		})

		// Auth
		v1.POST("/auth/register", authHandler.Register)
		v1.POST("/auth/login", authHandler.Login)

		// Public Catalog
		v1.GET("/products", productHandler.ListProducts)
		v1.GET("/products/:id", productHandler.GetProduct)
		v1.GET("/categories", productHandler.ListCategories)
		v1.GET("/flavors", productHandler.ListFlavors)
		v1.GET("/promotions", adminHandler.ListActivePromotions)
		v1.GET("/promotions/validate", adminHandler.ValidatePromotion)
		v1.POST("/promotions/apply", adminHandler.ApplyPromotion)
		v1.POST("/gift-boxes", orderHandler.CreateGiftBox)
		v1.GET("/payments/chapa/config", paymentHandler.GetChapaConfig)
		v1.GET("/payments/chapa/callback", paymentHandler.ChapaCallback)
		v1.POST("/payments/chapa/callback", paymentHandler.ChapaCallback)

		// Authenticated Customer Routes
		authGroup := v1.Group("")
		authGroup.Use(middleware.AuthRequired(cfg.JWTSecret))
		{
			authGroup.GET("/auth/me", authHandler.Me)

			// Shopping Cart
			authGroup.GET("/cart", cartHandler.GetCart)
			authGroup.POST("/cart/items", cartHandler.AddCartItem)
			authGroup.PATCH("/cart/items/:id", cartHandler.UpdateCartItem)
			authGroup.DELETE("/cart/items/:id", cartHandler.RemoveCartItem)
			authGroup.DELETE("/cart", cartHandler.ClearCart)

			// Orders & Payments
			authGroup.POST("/orders", orderHandler.CreateOrder)
			authGroup.GET("/orders/my", orderHandler.GetMyOrders)
			authGroup.POST("/payments/chapa/initialize", paymentHandler.InitializeChapaPayment)
			authGroup.GET("/payments/chapa/verify/:tx_ref", paymentHandler.VerifyChapaPayment)
		}

		// Admin Dashboard Routes (Protected by JWT + Admin Role)
		adminGroup := v1.Group("/admin")
		adminGroup.Use(middleware.AuthRequired(cfg.JWTSecret), middleware.AdminRequired())
		{
			// Product Management
			adminGroup.POST("/products", productHandler.CreateProduct)
			adminGroup.PUT("/products/:id", productHandler.UpdateProduct)
			adminGroup.DELETE("/products/:id", productHandler.DeleteProduct)
			adminGroup.POST("/products/:id/images", productHandler.UploadProductImage)
			adminGroup.DELETE("/products/:id/images/:imageId", productHandler.DeleteProductImage)
			adminGroup.PATCH("/products/:id/images/:imageId/primary", productHandler.SetPrimaryProductImage)

			// Category Management
			adminGroup.POST("/categories", productHandler.CreateCategory)
			adminGroup.PUT("/categories/:id", productHandler.UpdateCategory)
			adminGroup.DELETE("/categories/:id", productHandler.DeleteCategory)

			// Flavor Management
			adminGroup.GET("/flavors", productHandler.AdminListFlavors)
			adminGroup.POST("/flavors", productHandler.CreateFlavor)
			adminGroup.PUT("/flavors/:id", productHandler.UpdateFlavor)
			adminGroup.DELETE("/flavors/:id", productHandler.DeleteFlavor)

			// Inventory Management
			adminGroup.GET("/inventory", productHandler.GetInventory)
			adminGroup.PATCH("/products/:id/stock", productHandler.UpdateProductStock)

			// Order Management
			adminGroup.GET("/orders", orderHandler.AdminGetOrders)
			adminGroup.GET("/orders/:id", orderHandler.AdminGetOrder)
			adminGroup.PATCH("/orders/:id", orderHandler.AdminUpdateOrderStatus)

			// Customer Management
			adminGroup.GET("/customers", adminHandler.ListCustomers)
			adminGroup.GET("/customers/:id", adminHandler.GetCustomer)
			adminGroup.GET("/customers/:id/orders", adminHandler.GetCustomerOrders)

			// Promotions & Analytics
			adminGroup.GET("/promotions", adminHandler.ListPromotions)
			adminGroup.POST("/promotions", adminHandler.CreatePromotion)
			adminGroup.PUT("/promotions/:id", adminHandler.UpdatePromotion)
			adminGroup.DELETE("/promotions/:id", adminHandler.DeletePromotion)
			adminGroup.GET("/analytics", orderHandler.AdminAnalytics)
		}
	}

	return r
}

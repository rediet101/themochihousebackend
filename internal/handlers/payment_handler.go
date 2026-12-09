package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"mochi-house/internal/models"
	"mochi-house/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PaymentHandler struct {
	DB           *gorm.DB
	ChapaService *services.ChapaService
}

func (h *PaymentHandler) GetChapaConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"public_key":    h.ChapaService.PublicKey,
		"is_configured": h.ChapaService.IsConfigured(),
	})
}

func (h *PaymentHandler) InitializeChapaPayment(c *gin.Context) {
	var body struct {
		OrderID   uint   `json:"order_id" binding:"required"`
		Currency  string `json:"currency"`
		ReturnURL string `json:"return_url"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	uidVal, _ := c.Get("userID")
	userID, _ := uidVal.(uint)

	var order models.Order
	if err := h.DB.Preload("User").Preload("Payment").First(&order, body.OrderID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	if order.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "you do not own this order"})
		return
	}
	if order.Payment != nil && order.Payment.Status == "paid" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order is already paid"})
		return
	}

	firstName := order.ShippingName
	lastName := "Customer"
	if parts := strings.Fields(order.ShippingName); len(parts) > 1 {
		firstName = parts[0]
		lastName = strings.Join(parts[1:], " ")
	}
	email := ""
	if order.User != nil {
		email = order.User.Email
	}

	txRef := fmt.Sprintf("MH-CHAPA-%d-%d", order.ID, time.Now().Unix())

	if order.Payment == nil {
		payment := models.Payment{
			OrderID:        order.ID,
			Method:         "chapa",
			Status:         "pending",
			Amount:         order.TotalAmount,
			TransactionRef: txRef,
			PaidAt:         time.Now(),
		}
		if err := h.DB.Create(&payment).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create payment record"})
			return
		}
	} else {
		order.Payment.Method = "chapa"
		order.Payment.Status = "pending"
		order.Payment.TransactionRef = txRef
		if err := h.DB.Save(order.Payment).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update payment record"})
			return
		}
	}

	resp, err := h.ChapaService.InitializeTransaction(services.ChapaInitializeInput{
		Amount:      order.TotalAmount,
		Currency:    body.Currency,
		Email:       email,
		FirstName:   firstName,
		LastName:    lastName,
		PhoneNumber: order.ShippingPhone,
		TxRef:       txRef,
		ReturnURL:   body.ReturnURL,
		Title:       "Mochi House",
		Description: fmt.Sprintf("Payment for order %s", order.OrderNumber),
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"checkout_url": resp.Data.CheckoutURL,
		"tx_ref":       txRef,
		"public_key":   h.ChapaService.PublicKey,
	})
}

func (h *PaymentHandler) VerifyChapaPayment(c *gin.Context) {
	txRef := c.Param("tx_ref")
	var payment models.Payment
	if err := h.DB.Where("transaction_ref = ?", txRef).First(&payment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
		return
	}

	resp, err := h.ChapaService.VerifyTransaction(txRef)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	verified := strings.EqualFold(resp.Data.Status, "success")
	if verified {
		payment.Status = "paid"
		payment.PaidAt = time.Now()
	} else {
		payment.Status = "failed"
	}
	h.DB.Save(&payment)

	c.JSON(http.StatusOK, gin.H{
		"verified":     verified,
		"chapa_status": resp.Data.Status,
		"payment":      payment,
	})
}

func (h *PaymentHandler) ChapaCallback(c *gin.Context) {
	txRef := c.Query("trx_ref")
	if txRef == "" {
		txRef = c.Query("tx_ref")
	}
	if txRef == "" {
		var body struct {
			TrxRef string `json:"trx_ref"`
			TxRef  string `json:"tx_ref"`
		}
		if err := c.ShouldBindJSON(&body); err == nil {
			if body.TrxRef != "" {
				txRef = body.TrxRef
			} else {
				txRef = body.TxRef
			}
		}
	}
	if txRef == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tx_ref is required"})
		return
	}

	var payment models.Payment
	if err := h.DB.Where("transaction_ref = ?", txRef).First(&payment).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
		return
	}

	resp, err := h.ChapaService.VerifyTransaction(txRef)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	if strings.EqualFold(resp.Data.Status, "success") {
		payment.Status = "paid"
		payment.PaidAt = time.Now()
		h.DB.Save(&payment)
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "payment_status": payment.Status})
}

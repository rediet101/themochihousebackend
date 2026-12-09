package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ChapaService struct {
	PublicKey   string
	SecretKey   string
	BaseURL     string
	CallbackURL string
	ReturnURL   string
	HTTPClient  *http.Client
}

func NewChapaService(publicKey, secretKey, baseURL, callbackURL, returnURL string) *ChapaService {
	if baseURL == "" {
		baseURL = "https://api.chapa.co/v1"
	}
	return &ChapaService{
		PublicKey:   publicKey,
		SecretKey:   secretKey,
		BaseURL:     strings.TrimRight(baseURL, "/"),
		CallbackURL: callbackURL,
		ReturnURL:   returnURL,
		HTTPClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

type ChapaInitializeInput struct {
	Amount      float64
	Currency    string
	Email       string
	FirstName   string
	LastName    string
	PhoneNumber string
	TxRef       string
	ReturnURL   string
	Title       string
	Description string
}

type ChapaInitializeResponse struct {
	Message string `json:"message"`
	Status  string `json:"status"`
	Data    struct {
		CheckoutURL string `json:"checkout_url"`
	} `json:"data"`
}

type ChapaVerifyResponse struct {
	Message string `json:"message"`
	Status  string `json:"status"`
	Data    struct {
		FirstName string  `json:"first_name"`
		LastName  string  `json:"last_name"`
		Email     string  `json:"email"`
		Currency  string  `json:"currency"`
		Amount    float64 `json:"amount"`
		Charge    float64 `json:"charge"`
		Mode      string  `json:"mode"`
		Method    string  `json:"method"`
		Type      string  `json:"type"`
		Status    string  `json:"status"`
		Reference string  `json:"reference"`
		TxRef     string  `json:"tx_ref"`
	} `json:"data"`
}

func (s *ChapaService) IsConfigured() bool {
	return s.SecretKey != "" && s.SecretKey != "your-chapa-secret-key"
}

// InitializeTransaction calls Chapa's /transaction/initialize endpoint and returns the hosted checkout URL.
func (s *ChapaService) InitializeTransaction(input ChapaInitializeInput) (*ChapaInitializeResponse, error) {
	if !s.IsConfigured() {
		return nil, errors.New("CHAPA_SECRET_KEY is not configured in .env")
	}

	currency := input.Currency
	if currency == "" {
		currency = "ETB"
	}
	returnURL := input.ReturnURL
	if returnURL == "" {
		returnURL = s.ReturnURL
	}

	payload := map[string]interface{}{
		"amount":       fmt.Sprintf("%.2f", input.Amount),
		"currency":     currency,
		"email":        input.Email,
		"first_name":   input.FirstName,
		"last_name":    input.LastName,
		"phone_number": input.PhoneNumber,
		"tx_ref":       input.TxRef,
		"callback_url": s.CallbackURL,
		"return_url":   returnURL,
		"customization": map[string]string{
			"title":       input.Title,
			"description": input.Description,
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, s.BaseURL+"/transaction/initialize", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.SecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("chapa request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var parsed ChapaInitializeResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("invalid chapa response: %w", err)
	}
	if resp.StatusCode >= 400 || parsed.Status != "success" {
		return nil, fmt.Errorf("chapa initialize failed (%d): %s", resp.StatusCode, parsed.Message)
	}
	return &parsed, nil
}

// VerifyTransaction calls Chapa's /transaction/verify/:tx_ref endpoint to confirm payment status.
func (s *ChapaService) VerifyTransaction(txRef string) (*ChapaVerifyResponse, error) {
	if !s.IsConfigured() {
		return nil, errors.New("CHAPA_SECRET_KEY is not configured in .env")
	}

	req, err := http.NewRequest(http.MethodGet, s.BaseURL+"/transaction/verify/"+txRef, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.SecretKey)

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("chapa verify request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var parsed ChapaVerifyResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("invalid chapa verify response: %w", err)
	}
	if resp.StatusCode >= 400 || parsed.Status != "success" {
		return nil, fmt.Errorf("chapa verify failed (%d): %s", resp.StatusCode, parsed.Message)
	}
	return &parsed, nil
}

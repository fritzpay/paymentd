package ukbank

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/fritzpay/paymentd/pkg/service"
	"gopkg.in/inconshreveable/log15.v2"
)

// Handler handles UK bank transfer requests
type Handler struct {
	ctx *service.Context
	log log15.Logger
}

// NewHandler creates a new UK bank transfer handler
func NewHandler(ctx *service.Context) (*Handler, error) {
	h := &Handler{
		ctx: ctx,
		log: ctx.Log,
	}
	return h, nil
}

// TransferRequest represents a UK bank transfer request
type TransferRequest struct {
	RecipientName   string `json:"recipient_name" binding:"required"`
	RecipientIBAN   string `json:"recipient_iban" binding:"required"`
	RecipientBIC    string `json:"recipient_bic" binding:"required"`
	Amount          float64 `json:"amount" binding:"required"`
	Currency        string `json:"currency" binding:"required"`
	Reference       string `json:"reference"`
	Description     string `json:"description"`
	ScheduledDate   *time.Time `json:"scheduled_date"`
}

// TransferResponse represents the response to a UK bank transfer
type TransferResponse struct {
	TransactionID   string    `json:"transaction_id"`
	Status          string    `json:"status"`
	Amount          float64   `json:"amount"`
	Currency        string    `json:"currency"`
	Timestamp       time.Time `json:"timestamp"`
	EstimatedDelivery time.Time `json:"estimated_delivery"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// InitiateTransfer initiates a UK bank transfer without balance check
func (h *Handler) InitiateTransfer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "METHOD_NOT_ALLOWED",
			Message: "Only POST requests are allowed",
		})
		return
	}

	var req TransferRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.log.Warn("failed to decode transfer request", log15.Ctx{"err": err})
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "Failed to decode request body",
		})
		return
	}

	// Validate request
	if err := h.validateTransferRequest(&req); err != nil {
		h.log.Warn("invalid transfer request", log15.Ctx{"err": err, "request": req})
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "VALIDATION_ERROR",
			Message: err.Error(),
		})
		return
	}

	// Create transfer record in database (no balance check)
	transferID, err := h.createTransferRecord(&req)
	if err != nil {
		h.log.Error("failed to create transfer record", log15.Ctx{"err": err})
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "DATABASE_ERROR",
			Message: "Failed to create transfer",
		})
		return
	}

	// Initiate the actual bank transfer
	if err := h.initiateBankTransfer(transferID, &req); err != nil {
		h.log.Error("failed to initiate bank transfer", log15.Ctx{"err": err, "transferID": transferID})
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "TRANSFER_FAILED",
			Message: "Failed to initiate transfer with bank",
		})
		return
	}

	// Calculate estimated delivery (next business day for UK Faster Payments)
	estimatedDelivery := h.calculateEstimatedDelivery()

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(TransferResponse{
		TransactionID:     transferID,
		Status:            "INITIATED",
		Amount:            req.Amount,
		Currency:          req.Currency,
		Timestamp:         time.Now().UTC(),
		EstimatedDelivery: estimatedDelivery,
	})

	h.log.Info("transfer initiated", log15.Ctx{
		"transferID": transferID,
		"amount":     req.Amount,
		"currency":   req.Currency,
		"recipient":  req.RecipientName,
	})
}

// GetTransferStatus retrieves the status of a transfer
func (h *Handler) GetTransferStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "METHOD_NOT_ALLOWED",
			Message: "Only GET requests are allowed",
		})
		return
	}

	transferID := r.URL.Query().Get("transfer_id")
	if transferID == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "MISSING_PARAMETER",
			Message: "transfer_id query parameter is required",
		})
		return
	}

	status, err := h.getTransferStatus(transferID)
	if err != nil {
		h.log.Warn("failed to get transfer status", log15.Ctx{"err": err, "transferID": transferID})
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "TRANSFER_NOT_FOUND",
			Message: "Transfer not found",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(status)
}

// ValidateBankDetails validates UK bank account details
func (h *Handler) ValidateBankDetails(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "METHOD_NOT_ALLOWED",
			Message: "Only POST requests are allowed",
		})
		return
	}

	var req struct {
		IBAN string `json:"iban" binding:"required"`
		BIC  string `json:"bic" binding:"required"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{
			Code:    "INVALID_REQUEST",
			Message: "Failed to decode request body",
		})
		return
	}

	isValid := h.validateBankDetails(req.IBAN, req.BIC)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"valid": isValid,
		"iban":  req.IBAN,
		"bic":   req.BIC,
	})
}

// Helper methods

func (h *Handler) validateTransferRequest(req *TransferRequest) error {
	if req.RecipientName == "" {
		return fmt.Errorf("recipient_name is required")
	}
	if req.RecipientIBAN == "" {
		return fmt.Errorf("recipient_iban is required")
	}
	if req.RecipientBIC == "" {
		return fmt.Errorf("recipient_bic is required")
	}
	if req.Amount <= 0 {
		return fmt.Errorf("amount must be greater than 0")
	}
	if req.Currency != "GBP" && req.Currency != "EUR" {
		return fmt.Errorf("currency must be GBP or EUR")
	}

	// Validate IBAN format (basic check)
	if len(req.RecipientIBAN) < 15 || len(req.RecipientIBAN) > 34 {
		return fmt.Errorf("invalid IBAN format")
	}

	return nil
}

func (h *Handler) createTransferRecord(req *TransferRequest) (string, error) {
	// Generate transaction ID
	transferID := fmt.Sprintf("TXN-%d", time.Now().UnixNano())

	// Insert into database
	db := h.ctx.PaymentDB.Write()
	_, err := db.Exec(`
		INSERT INTO uk_transfers (
			transaction_id, recipient_name, recipient_iban, recipient_bic,
			amount, currency, reference, description, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, transferID, req.RecipientName, req.RecipientIBAN, req.RecipientBIC,
		req.Amount, req.Currency, req.Reference, req.Description, "INITIATED", time.Now())

	if err != nil {
		h.log.Error("database error creating transfer", log15.Ctx{"err": err})
		return "", err
	}

	return transferID, nil
}

func (h *Handler) initiateBankTransfer(transferID string, req *TransferRequest) error {
	// This would connect to actual UK bank APIs (e.g., Faster Payments, CHAPS, etc.)
	// For now, this is a placeholder
	h.log.Info("initiating bank transfer", log15.Ctx{
		"transferID": transferID,
		"recipient":  req.RecipientName,
		"amount":     req.Amount,
	})

	// Update status to PENDING in database
	db := h.ctx.PaymentDB.Write()
	_, err := db.Exec(
		`UPDATE uk_transfers SET status = ?, updated_at = ? WHERE transaction_id = ?`,
		"PENDING", time.Now(), transferID,
	)

	return err
}

func (h *Handler) getTransferStatus(transferID string) (*TransferResponse, error) {
	db := h.ctx.PaymentDB.Read()

	var amount float64
	var currency string
	var status string
	var createdAt time.Time

	err := db.QueryRow(`
		SELECT amount, currency, status, created_at
		FROM uk_transfers
		WHERE transaction_id = ?
	`, transferID).Scan(&amount, &currency, &status, &createdAt)

	if err != nil {
		return nil, err
	}

	return &TransferResponse{
		TransactionID:     transferID,
		Status:            status,
		Amount:            amount,
		Currency:          currency,
		Timestamp:         createdAt,
		EstimatedDelivery: h.calculateEstimatedDelivery(),
	}, nil
}

func (h *Handler) validateBankDetails(iban, bic string) bool {
	// Basic validation
	if len(iban) < 15 || len(iban) > 34 {
		return false
	}
	if len(bic) != 8 && len(bic) != 11 {
		return false
	}
	return true
}

func (h *Handler) calculateEstimatedDelivery() time.Time {
	// UK Faster Payments typically deliver within 2 hours
	// For evening/weekend, next business day
	now := time.Now().UTC()
	delivery := now.Add(2 * time.Hour)

	// If after 16:30, set to next business day
	if delivery.Hour() >= 16 && delivery.Minute() >= 30 {
		delivery = delivery.Add(24 * time.Hour)
	}

	return delivery
}

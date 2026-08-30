package bankapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"gopkg.in/inconshreveable/log15.v2"
)

// PaymentProcessor handles both sending and receiving payments
type PaymentProcessor struct {
	log              log15.Logger
	account          *BankAccount
	sendingQueue     chan *PaymentJob
	receivingQueue   chan *PaymentNotification
	processingCount  int
	completedCount   int
}

// BankAccount represents your bank account for sending payments
type BankAccount struct {
	AccountName      string
	AccountNumber    string
	IBAN             string
	BIC              string
	BankCode         string
	RoutingNumber    string
	AvailableBalance float64
	Currency         string
}

// PaymentJob represents an outgoing payment
type PaymentJob struct {
	PaymentID       string
	FromAccount     *BankAccount
	ToName          string
	ToIBAN          string
	ToBIC           string
	Amount          float64
	Currency        string
	Reference       string
	Description     string
	PaymentType     string      // "FASTER_PAYMENT", "CHAPS", "BACS"
	ScheduledDate   *time.Time
	Status          string
	RetryCount      int
	MaxRetries      int
	CreatedAt       time.Time
}

// PaymentNotification represents an incoming payment received
type PaymentNotification struct {
	PaymentID       string
	FromName        string
	FromIBAN        string
	FromBIC         string
	Amount          float64
	Currency        string
	Reference       string
	Description     string
	PaymentType     string
	ToAccount       *BankAccount
	Status          string
	ReceivedAt      time.Time
	BankReference   string
}

// SendPaymentRequest represents a request to send a payment
type SendPaymentRequest struct {
	PaymentID      string    `json:"payment_id"`
	ToName         string    `json:"to_name" binding:"required"`
	ToIBAN         string    `json:"to_iban" binding:"required"`
	ToBIC          string    `json:"to_bic" binding:"required"`
	Amount         float64   `json:"amount" binding:"required"`
	Currency       string    `json:"currency" binding:"required"`
	Reference      string    `json:"reference"`
	Description    string    `json:"description"`
	PaymentType    string    `json:"payment_type"` // "FASTER_PAYMENT", "CHAPS", "BACS"
	ScheduledDate  *time.Time `json:"scheduled_date"`
	Timestamp      time.Time `json:"timestamp"`
	Signature      string    `json:"signature"`
}

// SendPaymentResponse represents the response to a send payment request
type SendPaymentResponse struct {
	PaymentID       string    `json:"payment_id"`
	Status          string    `json:"status"`
	Amount          float64   `json:"amount"`
	Currency        string    `json:"currency"`
	BankReference   string    `json:"bank_reference"`
	Timestamp       time.Time `json:"timestamp"`
	EstimatedDelivery time.Time `json:"estimated_delivery"`
	Message         string    `json:"message"`
}

// ReceivePaymentNotification handles incoming payment notifications
type ReceivePaymentNotification struct {
	PaymentID     string    `json:"payment_id"`
	FromName      string    `json:"from_name"`
	FromIBAN      string    `json:"from_iban"`
	FromBIC       string    `json:"from_bic"`
	Amount        float64   `json:"amount"`
	Currency      string    `json:"currency"`
	Reference     string    `json:"reference"`
	Description   string    `json:"description"`
	ReceivedAt    time.Time `json:"received_at"`
	BankReference string    `json:"bank_reference"`
}

// PaymentStatusResponse represents payment status
type PaymentStatusResponse struct {
	PaymentID       string    `json:"payment_id"`
	Status          string    `json:"status"`
	Amount          float64   `json:"amount"`
	Currency        string    `json:"currency"`
	Reference       string    `json:"reference"`
	Direction       string    `json:"direction"` // "SEND" or "RECEIVE"
	Timestamp       time.Time `json:"timestamp"`
	BankReference   string    `json:"bank_reference"`
	ErrorMessage    string    `json:"error_message,omitempty"`
}

// AccountBalanceResponse represents account balance information
type AccountBalanceResponse struct {
	AccountName       string    `json:"account_name"`
	AccountNumber     string    `json:"account_number"`
	IBAN              string    `json:"iban"`
	BIC               string    `json:"bic"`
	AvailableBalance  float64   `json:"available_balance"`
	BookedBalance     float64   `json:"booked_balance"`
	Currency          string    `json:"currency"`
	LastUpdated       time.Time `json:"last_updated"`
}

// NewPaymentProcessor creates a new payment processor
func NewPaymentProcessor(account *BankAccount, log log15.Logger) *PaymentProcessor {
	return &PaymentProcessor{
		log:            log,
		account:        account,
		sendingQueue:   make(chan *PaymentJob, 5000),
		receivingQueue: make(chan *PaymentNotification, 5000),
	}
}

// Start starts the payment processor
func (pp *PaymentProcessor) Start(serverPort int) error {
	// Start payment processing workers
	for i := 0; i < 10; i++ {
		go pp.sendPaymentWorker(i)
	}

	// Start receiving payment listener
	go pp.receivePaymentListener()

	pp.log.Info("payment processor started", log15.Ctx{
		"account": pp.account.AccountName,
		"iban": pp.account.IBAN,
	})

	// Setup HTTP handlers for payment operations
	http.HandleFunc("/bank-api/v1/payment/send", pp.handleSendPayment)
	http.HandleFunc("/bank-api/v1/payment/status", pp.handlePaymentStatus)
	http.HandleFunc("/bank-api/v1/payment/receive-notification", pp.handleReceiveNotification)
	http.HandleFunc("/bank-api/v1/account/balance", pp.handleAccountBalance)
	http.HandleFunc("/bank-api/v1/payments/history", pp.handlePaymentHistory)

	return nil
}

// SendPayment sends a payment to a recipient
func (pp *PaymentProcessor) SendPayment(req *SendPaymentRequest) (*SendPaymentResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("payment request cannot be nil")
	}

	// Validate request
	if err := pp.validatePaymentRequest(req); err != nil {
		return nil, err
	}

	// Check available balance
	if pp.account.AvailableBalance < req.Amount {
		return nil, fmt.Errorf("insufficient funds: available %.2f, required %.2f", pp.account.AvailableBalance, req.Amount)
	}

	// Generate payment ID if not provided
	if req.PaymentID == "" {
		req.PaymentID = fmt.Sprintf("PAY-%d", time.Now().UnixNano())
	}

	// Determine payment type if not specified
	if req.PaymentType == "" {
		if req.Amount > 250000 {
			req.PaymentType = "CHAPS"
		} else if req.ScheduledDate != nil && req.ScheduledDate.After(time.Now().Add(24*time.Hour)) {
			req.PaymentType = "BACS"
		} else {
			req.PaymentType = "FASTER_PAYMENT"
		}
	}

	// Create payment job
	job := &PaymentJob{
		PaymentID:     req.PaymentID,
		FromAccount:   pp.account,
		ToName:        req.ToName,
		ToIBAN:        req.ToIBAN,
		ToBIC:         req.ToBIC,
		Amount:        req.Amount,
		Currency:      req.Currency,
		Reference:     req.Reference,
		Description:   req.Description,
		PaymentType:   req.PaymentType,
		ScheduledDate: req.ScheduledDate,
		Status:        "QUEUED",
		MaxRetries:    3,
		CreatedAt:     time.Now().UTC(),
	}

	// Add to processing queue
	pp.sendingQueue <- job
	pp.processingCount++

	// Calculate estimated delivery
	estimatedDelivery := pp.calculateDeliveryTime(req.PaymentType)

	pp.log.Info("payment queued", log15.Ctx{
		"paymentID": req.PaymentID,
		"amount": req.Amount,
		"type": req.PaymentType,
		"recipient": req.ToName,
	})

	return &SendPaymentResponse{
		PaymentID:         req.PaymentID,
		Status:            "QUEUED",
		Amount:            req.Amount,
		Currency:          req.Currency,
		Timestamp:         time.Now().UTC(),
		EstimatedDelivery: estimatedDelivery,
		Message:           fmt.Sprintf("Payment queued. Type: %s", req.PaymentType),
	}, nil
}

// ReceivePayment processes an incoming payment notification
func (pp *PaymentProcessor) ReceivePayment(notif *ReceivePaymentNotification) error {
	if notif == nil {
		return fmt.Errorf("payment notification cannot be nil")
	}

	if notif.PaymentID == "" {
		notif.PaymentID = fmt.Sprintf("INC-%d", time.Now().UnixNano())
	}

	// Create payment notification
	paymentNotif := &PaymentNotification{
		PaymentID:     notif.PaymentID,
		FromName:      notif.FromName,
		FromIBAN:      notif.FromIBAN,
		FromBIC:       notif.FromBIC,
		Amount:        notif.Amount,
		Currency:      notif.Currency,
		Reference:     notif.Reference,
		Description:   notif.Description,
		ToAccount:     pp.account,
		Status:        "RECEIVED",
		ReceivedAt:    time.Now().UTC(),
		BankReference: notif.BankReference,
	}

	// Add to receiving queue for processing
	pp.receivingQueue <- paymentNotif

	pp.log.Info("payment received", log15.Ctx{
		"paymentID": notif.PaymentID,
		"amount": notif.Amount,
		"from": notif.FromName,
	})

	return nil
}

// sendPaymentWorker processes outgoing payments
func (pp *PaymentProcessor) sendPaymentWorker(id int) {
	for job := range pp.sendingQueue {
		err := pp.processSendPayment(job)
		if err != nil {
			pp.log.Error("worker error", log15.Ctx{
				"workerId": id,
				"paymentID": job.PaymentID,
				"err": err,
			})

			// Retry logic
			if job.RetryCount < job.MaxRetries {
				job.RetryCount++
				pp.log.Info("retrying payment", log15.Ctx{
					"paymentID": job.PaymentID,
					"retryCount": job.RetryCount,
				})
				// Re-queue the job
				pp.sendingQueue <- job
			}
		} else {
			pp.completedCount++
		}
	}
}

// receivePaymentListener processes incoming payments
func (pp *PaymentProcessor) receivePaymentListener() {
	for notif := range pp.receivingQueue {
		err := pp.processReceivePayment(notif)
		if err != nil {
			pp.log.Error("error processing received payment", log15.Ctx{
				"paymentID": notif.PaymentID,
				"err": err,
			})
		} else {
			// Update account balance
			pp.account.AvailableBalance += notif.Amount
			pp.log.Info("payment processed", log15.Ctx{
				"paymentID": notif.PaymentID,
				"newBalance": pp.account.AvailableBalance,
			})
		}
	}
}

// processSendPayment processes a payment job
func (pp *PaymentProcessor) processSendPayment(job *PaymentJob) error {
	job.Status = "PROCESSING"

	// Simulate sending payment to bank
	pp.log.Info("sending payment to bank", log15.Ctx{
		"paymentID": job.PaymentID,
		"type": job.PaymentType,
		"amount": job.Amount,
	})

	// Update balance
	pp.account.AvailableBalance -= job.Amount

	// Mark as sent
	job.Status = "SUBMITTED"

	return nil
}

// processReceivePayment processes an incoming payment
func (pp *PaymentProcessor) processReceivePayment(notif *PaymentNotification) error {
	notif.Status = "PROCESSING"

	pp.log.Info("processing received payment", log15.Ctx{
		"paymentID": notif.PaymentID,
		"amount": notif.Amount,
	})

	// Mark as completed
	notif.Status = "COMPLETED"

	return nil
}

// validatePaymentRequest validates a payment request
func (pp *PaymentProcessor) validatePaymentRequest(req *SendPaymentRequest) error {
	if req.ToName == "" {
		return fmt.Errorf("recipient name is required")
	}
	if req.ToIBAN == "" {
		return fmt.Errorf("recipient IBAN is required")
	}
	if req.ToBIC == "" {
		return fmt.Errorf("recipient BIC is required")
	}
	if req.Amount <= 0 {
		return fmt.Errorf("amount must be greater than 0")
	}
	if req.Currency != "GBP" && req.Currency != "EUR" {
		return fmt.Errorf("currency must be GBP or EUR")
	}

	return nil
}

// calculateDeliveryTime calculates estimated delivery time based on payment type
func (pp *PaymentProcessor) calculateDeliveryTime(paymentType string) time.Time {
	now := time.Now().UTC()

	switch paymentType {
	case "FASTER_PAYMENT":
		return now.Add(2 * time.Hour)
	case "CHAPS":
		return now.Add(4 * time.Hour) // Same day, typically 4 hours
	case "BACS":
		return now.AddDate(0, 0, 3) // 3 business days
	default:
		return now.Add(2 * time.Hour)
	}
}

// HTTP Handlers

func (pp *PaymentProcessor) handleSendPayment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only POST allowed"})
		return
	}

	var req SendPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	resp, err := pp.SendPayment(&req)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(resp)
}

func (pp *PaymentProcessor) handlePaymentStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only GET allowed"})
		return
	}

	paymentID := r.URL.Query().Get("payment_id")
	if paymentID == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "payment_id required"})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(&PaymentStatusResponse{
		PaymentID: paymentID,
		Status:    "PROCESSING",
		Timestamp: time.Now().UTC(),
	})
}

func (pp *PaymentProcessor) handleReceiveNotification(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only POST allowed"})
		return
	}

	var notif ReceivePaymentNotification
	if err := json.NewDecoder(r.Body).Decode(&notif); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	err := pp.ReceivePayment(&notif)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "RECEIVED",
		"message": "Payment notification processed",
	})
}

func (pp *PaymentProcessor) handleAccountBalance(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only GET allowed"})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(&AccountBalanceResponse{
		AccountName:      pp.account.AccountName,
		AccountNumber:    pp.account.AccountNumber,
		IBAN:             pp.account.IBAN,
		BIC:              pp.account.BIC,
		AvailableBalance: pp.account.AvailableBalance,
		Currency:         pp.account.Currency,
		LastUpdated:      time.Now().UTC(),
	})
}

func (pp *PaymentProcessor) handlePaymentHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only GET allowed"})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"processing_count": pp.processingCount,
		"completed_count": pp.completedCount,
		"timestamp": time.Now().UTC(),
	})
}

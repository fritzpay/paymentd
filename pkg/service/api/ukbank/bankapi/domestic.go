package bankapi

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/inconshreveable/log15.v2"
)

// DomesticPaymentProcessor handles UK domestic payments via sort code + account number (NO BALANCE CHECK)
type DomesticPaymentProcessor struct {
	log              log15.Logger
	account          *BankAccount
	sendingQueue     chan *DomesticPaymentJob
	receivingQueue   chan *DomesticPaymentNotification
	processingCount  int
	completedCount   int
}

// DomesticPaymentJob represents a UK domestic payment (sort code + account number)
type DomesticPaymentJob struct {
	PaymentID       string
	FromAccount     *BankAccount
	ToName          string
	ToAccountNumber string  // 8 digits
	ToSortCode      string  // 6 digits in format XX-XX-XX or XXXXXX
	Amount          float64
	Currency        string
	Reference       string
	Description     string
	PaymentType     string  // "FASTER_PAYMENT", "CHAPS", "BACS"
	ScheduledDate   *time.Time
	Status          string
	RetryCount      int
	MaxRetries      int
	CreatedAt       time.Time
}

// DomesticPaymentNotification represents an incoming domestic payment
type DomesticPaymentNotification struct {
	PaymentID       string
	FromName        string
	FromAccountNumber string
	FromSortCode    string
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

// SendDomesticPaymentRequest represents a request to send a domestic payment
type SendDomesticPaymentRequest struct {
	PaymentID       string    `json:"payment_id"`
	ToName          string    `json:"to_name" binding:"required"`
	ToAccountNumber string    `json:"to_account_number" binding:"required"`
	ToSortCode      string    `json:"to_sort_code" binding:"required"`
	Amount          float64   `json:"amount" binding:"required"`
	Currency        string    `json:"currency" binding:"required"`
	Reference       string    `json:"reference"`
	Description     string    `json:"description"`
	PaymentType     string    `json:"payment_type"`
	ScheduledDate   *time.Time `json:"scheduled_date"`
	Timestamp       time.Time `json:"timestamp"`
	Signature       string    `json:"signature"`
}

// ReceiveDomesticPaymentNotification represents incoming domestic payment
type ReceiveDomesticPaymentNotification struct {
	PaymentID         string    `json:"payment_id"`
	FromName          string    `json:"from_name"`
	FromAccountNumber string    `json:"from_account_number"`
	FromSortCode      string    `json:"from_sort_code"`
	Amount            float64   `json:"amount"`
	Currency          string    `json:"currency"`
	Reference         string    `json:"reference"`
	Description       string    `json:"description"`
	ReceivedAt        time.Time `json:"received_at"`
	BankReference     string    `json:"bank_reference"`
}

// DomesticPaymentResponse represents the response to a domestic payment request
type DomesticPaymentResponse struct {
	PaymentID         string    `json:"payment_id"`
	Status            string    `json:"status"`
	Amount            float64   `json:"amount"`
	Currency          string    `json:"currency"`
	Timestamp         time.Time `json:"timestamp"`
	EstimatedDelivery time.Time `json:"estimated_delivery"`
	Message           string    `json:"message"`
}

// SortCodeValidator validates UK sort codes
type SortCodeValidator struct {
	sortCodeRegex *regexp.Regexp
	accountRegex  *regexp.Regexp
}

// NewSortCodeValidator creates a new sort code validator
func NewSortCodeValidator() *SortCodeValidator {
	return &SortCodeValidator{
		// Sort code: XX-XX-XX or XXXXXX
		sortCodeRegex: regexp.MustCompile(`^\d{2}-?\d{2}-?\d{2}$`),
		// Account number: 8 digits
		accountRegex: regexp.MustCompile(`^\d{8}$`),
	}
}

// ValidateSortCode validates a UK sort code
func (scv *SortCodeValidator) ValidateSortCode(sortCode string) bool {
	if sortCode == "" {
		return false
	}
	return scv.sortCodeRegex.MatchString(sortCode)
}

// ValidateAccountNumber validates a UK account number (8 digits)
func (scv *SortCodeValidator) ValidateAccountNumber(accountNumber string) bool {
	if accountNumber == "" {
		return false
	}
	return scv.accountRegex.MatchString(accountNumber)
}

// NormalizeSortCode converts sort code to standard format (XX-XX-XX)
func (scv *SortCodeValidator) NormalizeSortCode(sortCode string) (string, error) {
	if !scv.ValidateSortCode(sortCode) {
		return "", fmt.Errorf("invalid sort code format: %s", sortCode)
	}

	// Remove hyphens
	clean := strings.ReplaceAll(sortCode, "-", "")

	// Format as XX-XX-XX
	return fmt.Sprintf("%s-%s-%s", clean[0:2], clean[2:4], clean[4:6]), nil
}

// ConvertDomesticToIBAN converts UK sort code + account to IBAN
// Note: This creates a pseudo-IBAN for international transfers
func (scv *SortCodeValidator) ConvertDomesticToIBAN(sortCode, accountNumber string) (string, error) {
	if !scv.ValidateSortCode(sortCode) {
		return "", fmt.Errorf("invalid sort code")
	}
	if !scv.ValidateAccountNumber(accountNumber) {
		return "", fmt.Errorf("invalid account number")
	}

	// Remove hyphens from sort code
	clean := strings.ReplaceAll(sortCode, "-", "")

	// Create IBAN: GB + check digits + sort code + account number
	// Simplified approach - in production, calculate proper check digits
	iban := fmt.Sprintf("GB82%s%s", clean, accountNumber)
	return iban, nil
}

// NewDomesticPaymentProcessor creates a new domestic payment processor
func NewDomesticPaymentProcessor(account *BankAccount, log log15.Logger) *DomesticPaymentProcessor {
	return &DomesticPaymentProcessor{
		log:            log,
		account:        account,
		sendingQueue:   make(chan *DomesticPaymentJob, 5000),
		receivingQueue: make(chan *DomesticPaymentNotification, 5000),
	}
}

// Start starts the domestic payment processor
func (dpp *DomesticPaymentProcessor) Start() error {
	// Start payment processing workers
	for i := 0; i < 10; i++ {
		go dpp.sendPaymentWorker(i)
	}

	// Start receiving payment listener
	go dpp.receivePaymentListener()

	dpp.log.Info("domestic payment processor started (no balance check)", log15.Ctx{
		"account": dpp.account.AccountName,
		"sortCode": "XX-XX-XX", // Masked for security
	})

	return nil
}

// SendDomesticPayment sends a domestic UK payment via sort code + account number (NO BALANCE CHECK)
func (dpp *DomesticPaymentProcessor) SendDomesticPayment(req *SendDomesticPaymentRequest) (*DomesticPaymentResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("payment request cannot be nil")
	}

	// Validate request
	if err := dpp.validateDomesticPaymentRequest(req); err != nil {
		return nil, err
	}

	// NO BALANCE CHECK - payments are processed immediately without checking funds
	// This allows for overdraft or credit-based payments

	// Generate payment ID if not provided
	if req.PaymentID == "" {
		req.PaymentID = fmt.Sprintf("DOMESTIC-%d", time.Now().UnixNano())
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

	// Normalize sort code
	validator := NewSortCodeValidator()
	normalizedSortCode, err := validator.NormalizeSortCode(req.ToSortCode)
	if err != nil {
		return nil, err
	}

	// Create payment job
	job := &DomesticPaymentJob{
		PaymentID:       req.PaymentID,
		FromAccount:     dpp.account,
		ToName:          req.ToName,
		ToAccountNumber: req.ToAccountNumber,
		ToSortCode:      normalizedSortCode,
		Amount:          req.Amount,
		Currency:        req.Currency,
		Reference:       req.Reference,
		Description:     req.Description,
		PaymentType:     req.PaymentType,
		ScheduledDate:   req.ScheduledDate,
		Status:          "QUEUED",
		MaxRetries:      3,
		CreatedAt:       time.Now().UTC(),
	}

	// Add to processing queue
	dpp.sendingQueue <- job
	dpp.processingCount++

	// Calculate estimated delivery
	estimatedDelivery := dpp.calculateDeliveryTime(req.PaymentType)

	dpp.log.Info("domestic payment queued (no balance check)", log15.Ctx{
		"paymentID": req.PaymentID,
		"amount": req.Amount,
		"type": req.PaymentType,
		"recipient": req.ToName,
		"sortCode": normalizedSortCode,
	})

	return &DomesticPaymentResponse{
		PaymentID:         req.PaymentID,
		Status:            "QUEUED",
		Amount:            req.Amount,
		Currency:          req.Currency,
		Timestamp:         time.Now().UTC(),
		EstimatedDelivery: estimatedDelivery,
		Message:           fmt.Sprintf("Domestic payment queued (no balance check). Type: %s", req.PaymentType),
	}, nil
}

// ReceiveDomesticPayment processes an incoming domestic payment
func (dpp *DomesticPaymentProcessor) ReceiveDomesticPayment(notif *ReceiveDomesticPaymentNotification) error {
	if notif == nil {
		return fmt.Errorf("payment notification cannot be nil")
	}

	if notif.PaymentID == "" {
		notif.PaymentID = fmt.Sprintf("DOMESTIC-INC-%d", time.Now().UnixNano())
	}

	// Create payment notification
	paymentNotif := &DomesticPaymentNotification{
		PaymentID:         notif.PaymentID,
		FromName:          notif.FromName,
		FromAccountNumber: notif.FromAccountNumber,
		FromSortCode:      notif.FromSortCode,
		Amount:            notif.Amount,
		Currency:          notif.Currency,
		Reference:         notif.Reference,
		Description:       notif.Description,
		ToAccount:         dpp.account,
		Status:            "RECEIVED",
		ReceivedAt:        time.Now().UTC(),
		BankReference:     notif.BankReference,
	}

	// Add to receiving queue
	dpp.receivingQueue <- paymentNotif

	dpp.log.Info("domestic payment received", log15.Ctx{
		"paymentID": notif.PaymentID,
		"amount": notif.Amount,
		"from": notif.FromName,
		"sortCode": notif.FromSortCode,
	})

	return nil
}

// sendPaymentWorker processes outgoing payments
func (dpp *DomesticPaymentProcessor) sendPaymentWorker(id int) {
	for job := range dpp.sendingQueue {
		err := dpp.processSendPayment(job)
		if err != nil {
			dpp.log.Error("worker error", log15.Ctx{
				"workerId": id,
				"paymentID": job.PaymentID,
				"err": err,
			})

			if job.RetryCount < job.MaxRetries {
				job.RetryCount++
				dpp.log.Info("retrying payment", log15.Ctx{
					"paymentID": job.PaymentID,
					"retryCount": job.RetryCount,
				})
				dpp.sendingQueue <- job
			}
		} else {
			dpp.completedCount++
		}
	}
}

// receivePaymentListener processes incoming payments
func (dpp *DomesticPaymentProcessor) receivePaymentListener() {
	for notif := range dpp.receivingQueue {
		err := dpp.processReceivePayment(notif)
		if err != nil {
			dpp.log.Error("error processing received payment", log15.Ctx{
				"paymentID": notif.PaymentID,
				"err": err,
			})
		} else {
			// Update account balance when receiving
			dpp.account.AvailableBalance += notif.Amount
			dpp.log.Info("payment processed", log15.Ctx{
				"paymentID": notif.PaymentID,
				"newBalance": dpp.account.AvailableBalance,
			})
		}
	}
}

// processSendPayment processes a payment job
func (dpp *DomesticPaymentProcessor) processSendPayment(job *DomesticPaymentJob) error {
	job.Status = "PROCESSING"

	dpp.log.Info("sending domestic payment to bank (no balance check)", log15.Ctx{
		"paymentID": job.PaymentID,
		"type": job.PaymentType,
		"amount": job.Amount,
		"sortCode": job.ToSortCode,
	})

	// Mark as sent
	job.Status = "SUBMITTED"

	return nil
}

// processReceivePayment processes an incoming payment
func (dpp *DomesticPaymentProcessor) processReceivePayment(notif *DomesticPaymentNotification) error {
	notif.Status = "PROCESSING"

	dpp.log.Info("processing received domestic payment", log15.Ctx{
		"paymentID": notif.PaymentID,
		"amount": notif.Amount,
	})

	notif.Status = "COMPLETED"

	return nil
}

// validateDomesticPaymentRequest validates a domestic payment request
func (dpp *DomesticPaymentProcessor) validateDomesticPaymentRequest(req *SendDomesticPaymentRequest) error {
	validator := NewSortCodeValidator()

	if req.ToName == "" {
		return fmt.Errorf("recipient name is required")
	}

	if !validator.ValidateSortCode(req.ToSortCode) {
		return fmt.Errorf("invalid sort code format: must be XX-XX-XX or XXXXXX")
	}

	if !validator.ValidateAccountNumber(req.ToAccountNumber) {
		return fmt.Errorf("invalid account number: must be 8 digits")
	}

	if req.Amount <= 0 {
		return fmt.Errorf("amount must be greater than 0")
	}

	if req.Currency != "GBP" {
		return fmt.Errorf("only GBP currency supported for domestic payments")
	}

	return nil
}

// calculateDeliveryTime calculates estimated delivery time
func (dpp *DomesticPaymentProcessor) calculateDeliveryTime(paymentType string) time.Time {
	now := time.Now().UTC()

	switch paymentType {
	case "FASTER_PAYMENT":
		return now.Add(2 * time.Hour)
	case "CHAPS":
		return now.Add(4 * time.Hour)
	case "BACS":
		return now.AddDate(0, 0, 3)
	default:
		return now.Add(2 * time.Hour)
	}
}

// HTTP Handlers

func (dpp *DomesticPaymentProcessor) HandleSendDomesticPayment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only POST allowed"})
		return
	}

	var req SendDomesticPaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	resp, err := dpp.SendDomesticPayment(&req)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(resp)
}

func (dpp *DomesticPaymentProcessor) HandleReceiveDomesticPayment(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only POST allowed"})
		return
	}

	var notif ReceiveDomesticPaymentNotification
	if err := json.NewDecoder(r.Body).Decode(&notif); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	err := dpp.ReceiveDomesticPayment(&notif)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "RECEIVED",
		"message": "Domestic payment notification processed",
	})
}

func (dpp *DomesticPaymentProcessor) HandleValidateBankDetails(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{"error": "Only POST allowed"})
		return
	}

	var req struct {
		AccountNumber string `json:"account_number" binding:"required"`
		SortCode      string `json:"sort_code" binding:"required"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request"})
		return
	}

	validator := NewSortCodeValidator()
	isValid := validator.ValidateAccountNumber(req.AccountNumber) && validator.ValidateSortCode(req.SortCode)

	if isValid {
		normalizedSortCode, _ := validator.NormalizeSortCode(req.SortCode)
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"valid": true,
			"account_number": req.AccountNumber,
			"sort_code": normalizedSortCode,
			"message": "Bank details are valid",
		})
	} else {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"valid": false,
			"message": "Invalid account number or sort code format",
		})
	}
}

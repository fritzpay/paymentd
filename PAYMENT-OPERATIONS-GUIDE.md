# Sending and Receiving Payments Guide

## Overview

The Payment Processor handles both sending outgoing payments and receiving incoming payments through your bank account.

## Features

### Send Payments
- Multiple payment types: Faster Payments, CHAPS, Bacs
- Automatic payment type selection based on amount
- Scheduled payments support
- Balance checking
- Retry logic for failed payments
- Real-time processing queue

### Receive Payments
- Incoming payment notifications
- Automatic balance updates
- Payment tracking and history
- Multiple payment format support

## API Endpoints

### 1. Send Payment

**POST** `/bank-api/v1/payment/send`

Send an outgoing payment to a recipient.

#### Request

```json
{
  "payment_id": "PAY-1725052800000000000",
  "to_name": "Jane Smith",
  "to_iban": "GB82WEST12345698765432",
  "to_bic": "WESTGB2L",
  "amount": 250.00,
  "currency": "GBP",
  "reference": "INV-2024-001",
  "description": "Payment for goods",
  "payment_type": "FASTER_PAYMENT",
  "timestamp": "2024-08-30T12:00:00Z",
  "signature": "f7c3bc1d808e04732d93513012108641dbe7d9c142fc714b4e6b88425e8326e1"
}
```

#### Response

```json
{
  "payment_id": "PAY-1725052800000000000",
  "status": "QUEUED",
  "amount": 250.00,
  "currency": "GBP",
  "timestamp": "2024-08-30T12:00:00Z",
  "estimated_delivery": "2024-08-30T14:00:00Z",
  "message": "Payment queued. Type: FASTER_PAYMENT"
}
```

#### Payment Types

- **FASTER_PAYMENT**: 2-hour settlement, up to £250,000
- **CHAPS**: Same-day settlement, unlimited amounts (minimum £250,000 recommended)
- **BACS**: 3 business day settlement, lower cost

If payment_type is not specified, it's automatically determined:
- Amount > £250,000 → CHAPS
- Scheduled date > 24 hours → BACS
- Otherwise → FASTER_PAYMENT

### 2. Check Payment Status

**GET** `/bank-api/v1/payment/status?payment_id=PAY-1725052800000000000`

Check the status of a sent or received payment.

#### Response

```json
{
  "payment_id": "PAY-1725052800000000000",
  "status": "SUBMITTED",
  "amount": 250.00,
  "currency": "GBP",
  "reference": "INV-2024-001",
  "direction": "SEND",
  "timestamp": "2024-08-30T12:00:00Z",
  "bank_reference": "BNK20240830000001"
}
```

#### Status Values

- **QUEUED**: Payment added to processing queue
- **PROCESSING**: Currently being processed
- **SUBMITTED**: Sent to bank clearing network
- **SETTLED**: Cleared and transferred
- **COMPLETED**: Recipient confirmed receipt
- **FAILED**: Payment failed (with error message)

### 3. Receive Payment Notification

**POST** `/bank-api/v1/payment/receive-notification`

Process an incoming payment notification from the bank.

#### Request

```json
{
  "payment_id": "INC-1725052800000000000",
  "from_name": "John Company Ltd",
  "from_iban": "GB82WEST98765432123456",
  "from_bic": "WESTGB2L",
  "amount": 500.00,
  "currency": "GBP",
  "reference": "INVOICE-789",
  "description": "Payment for services rendered",
  "received_at": "2024-08-30T11:30:00Z",
  "bank_reference": "BNK20240830000002"
}
```

#### Response

```json
{
  "status": "RECEIVED",
  "message": "Payment notification processed"
}
```

### 4. Get Account Balance

**GET** `/bank-api/v1/account/balance`

Retrieve current account balance and details.

#### Response

```json
{
  "account_name": "Your Business Ltd",
  "account_number": "12345678",
  "iban": "GB82WESTXXXXXXXXXXXXXXXX",
  "bic": "WESTGB2L",
  "available_balance": 10000.50,
  "booked_balance": 12000.00,
  "currency": "GBP",
  "last_updated": "2024-08-30T12:05:00Z"
}
```

### 5. Get Payment History

**GET** `/bank-api/v1/payments/history`

Retrieve payment processing statistics.

#### Response

```json
{
  "processing_count": 450,
  "completed_count": 445,
  "timestamp": "2024-08-30T12:05:00Z"
}
```

## Configuration

### Setup Bank Account

```go
import (
	"github.com/fritzpay/paymentd/pkg/service/api/ukbank/bankapi"
)

// Create your bank account
account := &bankapi.BankAccount{
	AccountName:     "Your Business Ltd",
	AccountNumber:   "12345678",
	IBAN:            "GB82WESTXXXXXXXXXXXXXXXX",
	BIC:             "WESTGB2L",
	BankCode:        "BARCGB22",
	RoutingNumber:   "20-65-18",
	AvailableBalance: 50000.00,
	Currency:        "GBP",
}

// Create payment processor
processor := bankapi.NewPaymentProcessor(account, log)
err := processor.Start(9090)
```

### Configuration File

```yaml
uk_transfers:
  payment_processor:
    enabled: true
    
    account:
      account_name: "Your Business Ltd"
      account_number: "12345678"
      iban: "GB82WESTXXXXXXXXXXXXXXXX"
      bic: "WESTGB2L"
      bank_code: "BARCGB22"
      routing_number: "20-65-18"
      initial_balance: 50000.00
      currency: "GBP"
    
    workers:
      send_workers: 10
      receive_workers: 5
    
    queue_size: 5000
    
    retry:
      max_retries: 3
      retry_delay_ms: 1000
```

## Examples

### Send Payment (Faster Payments)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "Jane Smith",
    "to_iban": "GB82WEST12345698765432",
    "to_bic": "WESTGB2L",
    "amount": 150.00,
    "currency": "GBP",
    "reference": "INV-001",
    "description": "Invoice payment",
    "payment_type": "FASTER_PAYMENT",
    "timestamp": "2024-08-30T12:00:00Z",
    "signature": "f7c3bc1d808e04732d93513012108641dbe7d9c142fc714b4e6b88425e8326e1"
  }'
```

### Send Large Payment (CHAPS)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "Major Corp Ltd",
    "to_iban": "GB82HSBCXXXXXXXXXXXXXXXX",
    "to_bic": "HSBCGB40",
    "amount": 500000.00,
    "currency": "GBP",
    "reference": "PURCHASE-LRG-001",
    "description": "Large purchase order",
    "payment_type": "CHAPS",
    "timestamp": "2024-08-30T12:00:00Z",
    "signature": "f7c3bc1d808e04732d93513012108641dbe7d9c142fc714b4e6b88425e8326e1"
  }'
```

### Schedule Payment (Bacs)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "Supplier Co",
    "to_iban": "GB82BARCLAYS123456789",
    "to_bic": "BARCGB22",
    "amount": 5000.00,
    "currency": "GBP",
    "reference": "MONTHLY-001",
    "description": "Monthly supplier payment",
    "payment_type": "BACS",
    "scheduled_date": "2024-09-05T09:00:00Z",
    "timestamp": "2024-08-30T12:00:00Z",
    "signature": "f7c3bc1d808e04732d93513012108641dbe7d9c142fc714b4e6b88425e8326e1"
  }'
```

### Check Account Balance

```bash
curl http://localhost:9090/bank-api/v1/account/balance
```

### Receive Payment

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/receive-notification \
  -H "Content-Type: application/json" \
  -d '{
    "from_name": "Client Company",
    "from_iban": "GB82MIDL12345678901234",
    "from_bic": "MIDLGB22",
    "amount": 1500.00,
    "currency": "GBP",
    "reference": "INVOICE-PD-0001",
    "description": "Payment for rendered services",
    "received_at": "2024-08-30T10:30:00Z",
    "bank_reference": "BNK20240830001234"
  }'
```

## Database Integration

### Payment Tracking Table

```sql
CREATE TABLE IF NOT EXISTS bank_payments (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  payment_id VARCHAR(64) NOT NULL UNIQUE,
  direction VARCHAR(10) NOT NULL,  -- 'SEND' or 'RECEIVE'
  from_iban VARCHAR(34),
  from_bic VARCHAR(11),
  from_name VARCHAR(255),
  to_iban VARCHAR(34),
  to_bic VARCHAR(11),
  to_name VARCHAR(255),
  amount DECIMAL(18, 2) NOT NULL,
  currency VARCHAR(3) NOT NULL,
  reference VARCHAR(255),
  description TEXT,
  payment_type VARCHAR(50),
  status VARCHAR(50) NOT NULL,
  bank_reference VARCHAR(64),
  error_message TEXT,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_payment_id (payment_id),
  INDEX idx_status (status),
  INDEX idx_direction (direction),
  INDEX idx_created_at (created_at)
);
```

## Business Logic

### Payment Type Selection

```go
// Automatic payment type selection based on rules:

if amount > 250000 {
    paymentType = "CHAPS"  // For very large amounts
} else if scheduledDate != nil && scheduledDate.After(time.Now().Add(24*time.Hour)) {
    paymentType = "BACS"   // For scheduled future payments
} else {
    paymentType = "FASTER_PAYMENT"  // Default for immediate payments
}
```

### Estimated Delivery Times

- **Faster Payments**: 2 hours from submission
- **CHAPS**: Same business day (typically 4 hours)
- **Bacs**: 3 business days

### Balance Management

```go
// Sending: Balance decreases
if availableBalance < paymentAmount {
    return error("insufficient funds")
}
availableBalance -= paymentAmount

// Receiving: Balance increases
availableBalance += incomingAmount
```

## Monitoring & Metrics

### Key Metrics

```sql
-- Daily payment volume
SELECT DATE(created_at) as date, SUM(amount) as total_volume, COUNT(*) as count
FROM bank_payments
GROUP BY DATE(created_at);

-- Payment type breakdown
SELECT payment_type, COUNT(*) as count, SUM(amount) as total
FROM bank_payments
WHERE direction = 'SEND'
GROUP BY payment_type;

-- Failed payments
SELECT payment_id, amount, error_message
FROM bank_payments
WHERE status = 'FAILED'
ORDER BY created_at DESC;

-- Processing time
SELECT AVG(TIMESTAMPDIFF(SECOND, created_at, updated_at)) as avg_seconds
FROM bank_payments
WHERE status = 'COMPLETED';
```

## Error Handling

### Common Errors

1. **Insufficient Funds**
   ```
   {"error": "insufficient funds: available 5000.00, required 10000.00"}
   ```

2. **Invalid IBAN**
   ```
   {"error": "recipient IBAN is required"}
   ```

3. **Network Error**
   - Automatic retry (up to 3 times)
   - Payment remains in queue until successful or max retries exceeded

## Security Considerations

1. **Authentication**: HMAC-SHA256 signature verification
2. **Encryption**: TLS 1.2+ for all communications
3. **Balance Verification**: Check before sending
4. **Audit Logging**: All transactions logged
5. **Rate Limiting**: Prevent abuse

## Testing Checklist

- ✅ Send Faster Payment
- ✅ Send CHAPS payment
- ✅ Schedule Bacs payment
- ✅ Check account balance
- ✅ Receive incoming payment
- ✅ Verify balance updates
- ✅ Check payment history
- ✅ Test error handling
- ✅ Verify retry logic
- ✅ Load testing with multiple concurrent payments

## Production Deployment

1. Verify bank account credentials
2. Test with small amounts first
3. Monitor processing queue
4. Set up alerts for failures
5. Implement backup payment method
6. Regular balance reconciliation
7. Audit log retention (7+ years)

## Support

For issues or questions about payment processing, refer to the main [CUSTOM-BANK-API-GUIDE.md](CUSTOM-BANK-API-GUIDE.md).

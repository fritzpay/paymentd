# UK Domestic Payments (Sort Code + Account Number)

Send and receive payments using traditional UK bank details (sort code and 8-digit account number).

## Overview

This implementation enables:
- ✅ Sending payments to any UK bank account via sort code + account number
- ✅ Receiving payments from any UK bank account
- ✅ Sort code & account number validation
- ✅ Automatic payment type selection
- ✅ Support for Faster Payments, CHAPS, and Bacs
- ✅ Real-time processing with retry logic

## API Endpoints

### 1. Send Domestic Payment

**POST** `/bank-api/v1/payment/domestic/send`

Send a payment using sort code and account number.

#### Request

```json
{
  "payment_id": "DOMESTIC-1725052800000000000",
  "to_name": "John Smith",
  "to_account_number": "12345678",
  "to_sort_code": "20-65-18",
  "amount": 250.00,
  "currency": "GBP",
  "reference": "INV-2024-001",
  "description": "Payment for invoice",
  "payment_type": "FASTER_PAYMENT",
  "timestamp": "2024-08-30T12:00:00Z",
  "signature": "f7c3bc1d808e04732d93513012108641dbe7d9c142fc714b4e6b88425e8326e1"
}
```

#### Response

```json
{
  "payment_id": "DOMESTIC-1725052800000000000",
  "status": "QUEUED",
  "amount": 250.00,
  "currency": "GBP",
  "timestamp": "2024-08-30T12:00:00Z",
  "estimated_delivery": "2024-08-30T14:00:00Z",
  "message": "Domestic payment queued. Type: FASTER_PAYMENT"
}
```

### 2. Receive Domestic Payment Notification

**POST** `/bank-api/v1/payment/domestic/receive`

Process an incoming domestic payment notification.

#### Request

```json
{
  "payment_id": "DOMESTIC-INC-1725052800000000000",
  "from_name": "Jane Supplier Ltd",
  "from_account_number": "87654321",
  "from_sort_code": "40-05-20",
  "amount": 500.00,
  "currency": "GBP",
  "reference": "INVOICE-SUP-789",
  "description": "Payment for goods supplied",
  "received_at": "2024-08-30T11:30:00Z",
  "bank_reference": "BNK20240830000456"
}
```

#### Response

```json
{
  "status": "RECEIVED",
  "message": "Domestic payment notification processed"
}
```

### 3. Validate Bank Details

**POST** `/bank-api/v1/payment/domestic/validate`

Validate sort code and account number format.

#### Request

```json
{
  "account_number": "12345678",
  "sort_code": "20-65-18"
}
```

#### Response (Valid)

```json
{
  "valid": true,
  "account_number": "12345678",
  "sort_code": "20-65-18",
  "message": "Bank details are valid"
}
```

#### Response (Invalid)

```json
{
  "valid": false,
  "message": "Invalid account number or sort code format"
}
```

## Sort Code & Account Number Validation

### Sort Code Format

- **Format**: `XX-XX-XX` or `XXXXXX` (6 digits)
- **Valid Examples**:
  - `20-65-18` (Barclays)
  - `40-05-20` (HSBC)
  - `30-96-26` (Lloyds)
  - `206518` (without hyphens)

- **Invalid Examples**:
  - `2065-18` (incorrect hyphen placement)
  - `206518A` (contains letters)
  - `20-65` (too short)

### Account Number Format

- **Format**: Exactly 8 digits
- **Valid Examples**:
  - `12345678`
  - `87654321`
  - `00000001`

- **Invalid Examples**:
  - `1234567` (only 7 digits)
  - `123456789` (9 digits)
  - `1234567A` (contains letter)

## Examples

### Send Faster Payment (2 hours)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "John Smith",
    "to_account_number": "12345678",
    "to_sort_code": "20-65-18",
    "amount": 100.50,
    "currency": "GBP",
    "reference": "INVOICE-001",
    "description": "Payment for services",
    "payment_type": "FASTER_PAYMENT"
  }'
```

### Send Large Payment (CHAPS - Same Day)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "Major Company Ltd",
    "to_account_number": "98765432",
    "to_sort_code": "40-05-20",
    "amount": 300000.00,
    "currency": "GBP",
    "reference": "PURCHASE-LRG-001",
    "payment_type": "CHAPS"
  }'
```

### Schedule Payment (Bacs - 3 Days)

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/send \
  -H "Content-Type: application/json" \
  -d '{
    "to_name": "Regular Supplier",
    "to_account_number": "11223344",
    "to_sort_code": "30-96-26",
    "amount": "5000.00",
    "currency": "GBP",
    "reference": "MONTHLY-PAYMENT",
    "payment_type": "BACS",
    "scheduled_date": "2024-09-05T09:00:00Z"
  }'
```

### Validate Bank Details

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/validate \
  -H "Content-Type: application/json" \
  -d '{
    "account_number": "12345678",
    "sort_code": "20-65-18"
  }'
```

### Receive Payment

```bash
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/receive \
  -H "Content-Type: application/json" \
  -d '{
    "from_name": "Client Company Ltd",
    "from_account_number": "55443322",
    "from_sort_code": "40-05-20",
    "amount": 750.00,
    "currency": "GBP",
    "reference": "INVOICE-PD-2024",
    "description": "Invoice payment received",
    "bank_reference": "BNK20240830777888"
  }'
```

## Payment Type Selection

If `payment_type` is not specified, it's automatically determined:

```go
if amount > 250000 {
    paymentType = "CHAPS"  // Large amounts - same day
} else if scheduledDate != nil && scheduledDate.After(now + 24h) {
    paymentType = "BACS"   // Future payments - 3 days
} else {
    paymentType = "FASTER_PAYMENT"  // Default - 2 hours
}
```

## Payment Methods Comparison

| Method | Settlement | Max Amount | Min Amount | Cost | Use Case |
|--------|-----------|-----------|-----------|------|----------|
| **Faster Payments** | 2 hours | £250,000 | £0.01 | Higher | Immediate payments |
| **CHAPS** | Same day | Unlimited | £250,000 | Higher | Large urgent payments |
| **Bacs** | 3 days | Unlimited | £0.01 | Lower | Bulk/scheduled payments |

## Configuration

```yaml
uk_transfers:
  domestic_payments:
    enabled: true
    
    account:
      account_name: "Your Business Ltd"
      account_number: "12345678"
      sort_code: "20-65-18"
      bank_code: "BARCGB22"
      initial_balance: 100000.00
      currency: "GBP"
    
    workers:
      send_workers: 10
      receive_workers: 5
    
    queue_size: 5000
    
    retry:
      max_retries: 3
      retry_delay_ms: 1000
```

## Database Schema

```sql
CREATE TABLE IF NOT EXISTS domestic_payments (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  payment_id VARCHAR(64) NOT NULL UNIQUE,
  direction VARCHAR(10) NOT NULL,  -- 'SEND' or 'RECEIVE'
  from_account_number VARCHAR(8),
  from_sort_code VARCHAR(8),
  from_name VARCHAR(255),
  to_account_number VARCHAR(8),
  to_sort_code VARCHAR(8),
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
  INDEX idx_created_at (created_at),
  INDEX idx_sort_code (to_sort_code, to_account_number)
);
```

## Error Handling

### Invalid Sort Code

```json
{
  "error": "invalid sort code format: must be XX-XX-XX or XXXXXX"
}
```

### Invalid Account Number

```json
{
  "error": "invalid account number: must be 8 digits"
}
```

### Insufficient Funds

```json
{
  "error": "insufficient funds: available 5000.00, required 10000.00"
}
```

### Missing Recipient Name

```json
{
  "error": "recipient name is required"
}
```

## Common UK Bank Sort Codes

| Bank | Sort Code | Example Account |
|------|----------|------------------|
| Barclays | 20-65-18 | 12345678 |
| HSBC | 40-05-20 | 87654321 |
| Lloyds | 30-96-26 | 11223344 |
| Santander | 09-01-29 | 55443322 |
| RBS | 83-86-20 | 66778899 |
| NatWest | 60-15-27 | 99887766 |
| TSB | 77-04-82 | 44332211 |
| Metro Bank | 23-05-80 | 12121212 |

## Monitoring

### Key Metrics

```sql
-- Daily domestic payment volume
SELECT DATE(created_at) as date, COUNT(*) as count, SUM(amount) as total
FROM domestic_payments
WHERE direction = 'SEND'
GROUP BY DATE(created_at);

-- Payment type distribution
SELECT payment_type, COUNT(*) as count, SUM(amount) as total
FROM domestic_payments
WHERE direction = 'SEND'
GROUP BY payment_type;

-- Failed payments by sort code
SELECT to_sort_code, to_name, COUNT(*) as failures
FROM domestic_payments
WHERE status = 'FAILED'
GROUP BY to_sort_code, to_name;
```

## Testing

### Validate Test Sort Codes

```bash
# Valid
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/validate \
  -H "Content-Type: application/json" \
  -d '{"account_number": "12345678", "sort_code": "20-65-18"}'

# Also valid (without hyphens)
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/validate \
  -H "Content-Type: application/json" \
  -d '{"account_number": "12345678", "sort_code": "206518"}'

# Invalid (wrong format)
curl -X POST http://localhost:9090/bank-api/v1/payment/domestic/validate \
  -H "Content-Type: application/json" \
  -d '{"account_number": "1234567", "sort_code": "20-65-18"}'
```

## Next Steps

1. ✅ Enable domestic payment processor
2. ✅ Configure your bank account details
3. ✅ Test with validation endpoint
4. ✅ Send test payments
5. ✅ Set up payment monitoring
6. ✅ Deploy to production

## Support

For more information about UK bank details, see:
- [UK Finance](https://www.ukfinance.org.uk/)
- [Payments UK](https://www.paymentsuk.org.uk/)
- Your bank's API documentation

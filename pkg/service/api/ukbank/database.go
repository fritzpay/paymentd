package ukbank

import (
	"database/sql"
	"fmt"
)

// InitializeDatabase creates the necessary tables for UK bank transfers
func InitializeDatabase(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS uk_transfers (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		transaction_id VARCHAR(64) NOT NULL UNIQUE,
		recipient_name VARCHAR(255) NOT NULL,
		recipient_iban VARCHAR(34) NOT NULL,
		recipient_bic VARCHAR(11) NOT NULL,
		amount DECIMAL(18, 2) NOT NULL,
		currency VARCHAR(3) NOT NULL,
		reference VARCHAR(255),
		description TEXT,
		status VARCHAR(50) NOT NULL DEFAULT 'INITIATED',
		bank_reference VARCHAR(64),
		error_code VARCHAR(50),
		error_message TEXT,
		scheduled_date DATETIME,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		INDEX idx_transaction_id (transaction_id),
		INDEX idx_status (status),
		INDEX idx_created_at (created_at)
	)
	`

	_, err := db.Exec(schema)
	if err != nil {
		return fmt.Errorf("failed to create uk_transfers table: %w", err)
	}

	return nil
}

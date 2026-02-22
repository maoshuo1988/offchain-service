package db

import "time"

// User represents a wallet-authenticated user.
// Address is stored lowercase.
type User struct {
	ID            string    `gorm:"primaryKey;size:66"`
	Address       string    `gorm:"uniqueIndex;size:42;not null"`
	FirstLoginAt  time.Time `gorm:"not null"`
	LastLoginAt   time.Time `gorm:"not null"`
	LoginCount    uint64    `gorm:"not null"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Market represents a market created onchain and persisted offchain.
// Notes:
// - IDs are stored as 0x-prefixed hex of bytes32.
// - Address/TxHash are stored lowercase 0x-hex.
// - CreatedBy is the operator (logged-in admin) who requested creation.
// - Maker is the onchain msg.sender (server hot wallet) used to broadcast tx.
type Market struct {
	ID               string    `gorm:"primaryKey;size:66"` // marketId as 0x + 64 hex
	QuestionText     string    `gorm:"type:text;not null"`
	InitialLiquidity string    `gorm:"type:text;not null"` // uint256 base10

	QuestionID   string `gorm:"size:66;not null"`
	ConditionID  string `gorm:"size:66;not null"`
	UnifiedMarket string `gorm:"size:42;not null"`
	CollateralToken string `gorm:"size:42;not null"`
	Oracle       string `gorm:"size:42;not null"`

	TxHash      string `gorm:"uniqueIndex;size:66;not null"`
	BlockNumber uint64 `gorm:"not null"`
	Maker       string `gorm:"size:42;not null"`
	CreatedBy   string `gorm:"size:42;not null"`

	CreatedAt time.Time
	UpdatedAt time.Time
}

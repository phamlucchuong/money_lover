package transaction

import (
	"time"

	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"

	"github.com/google/uuid"
)

type CreateTransactionRequest struct {
	WalletID             uuid.UUID      `json:"wallet_id" validate:"required"`
	CategoryID           uuid.UUID      `json:"category_id" validate:"required"`
	Amount               int64          `json:"amount" validate:"required,gt=0"`
	Note                 string         `json:"note" validate:"omitempty,max=1000"`
	OccurredAt           *time.Time     `json:"occurred_at"`
	ExcludeFromReport    bool           `json:"exclude_from_report"`
	Attachments          []string       `json:"attachments" validate:"omitempty,max=10,dive,max=2048"`
	DebtDirection        *DebtDirection `json:"debt_direction,omitempty" validate:"omitempty,oneof=LEND COLLECT"`
	DebtStatus           *DebtStatus    `json:"debt_status,omitempty" validate:"omitempty,oneof=PENDING COMPLETED"`
	RelatedTransactionID *uuid.UUID     `json:"related_transaction_id"`
}

type UpdateTransactionRequest struct {
	WalletID          *uuid.UUID     `json:"wallet_id"`
	CategoryID        *uuid.UUID     `json:"category_id"`
	Amount            *int64         `json:"amount,omitempty" validate:"omitempty,gt=0"`
	Note              *string        `json:"note,omitempty" validate:"omitempty,max=1000"`
	OccurredAt        *time.Time     `json:"occurred_at"`
	ExcludeFromReport *bool          `json:"exclude_from_report"`
	Attachments       []string       `json:"attachments" validate:"omitempty,max=10,dive,max=2048"`
	ClearAttachments  bool           `json:"clear_attachments"`
	DebtDirection     *DebtDirection `json:"debt_direction,omitempty" validate:"omitempty,oneof=LEND COLLECT"`
	DebtStatus        *DebtStatus    `json:"debt_status,omitempty" validate:"omitempty,oneof=PENDING COMPLETED"`
}

type TransactionResponse struct {
	ID                   uuid.UUID               `json:"id"`
	WalletID             uuid.UUID               `json:"wallet_id"`
	CategoryID           uuid.UUID               `json:"category_id"`
	CategoryType         txcategory.CategoryType `json:"category_type"`
	Amount               int64                   `json:"amount"`
	SignedAmount         int64                   `json:"signed_amount"`
	Note                 string                  `json:"note"`
	OccurredAt           time.Time               `json:"occurred_at"`
	ExcludeFromReport    bool                    `json:"exclude_from_report"`
	Attachments          []string                `json:"attachments"`
	DebtDirection        *DebtDirection          `json:"debt_direction,omitempty"`
	DebtStatus           DebtStatus              `json:"debt_status"`
	RelatedTransactionID *uuid.UUID              `json:"related_transaction_id,omitempty"`
	UserID               uuid.UUID               `json:"user_id"`
	CreatedAt            time.Time               `json:"created_at"`
	UpdatedAt            time.Time               `json:"updated_at"`
}

type TransactionFilter struct {
	WalletID          *uuid.UUID
	CategoryID        *uuid.UUID
	Type              *txcategory.CategoryType
	DateFrom          *time.Time
	DateTo            *time.Time
	DebtStatus        *DebtStatus
	ExcludeFromReport *bool
	Search            string
}

type SummaryItem struct {
	Type     string `json:"type"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	Count    int64  `json:"count"`
}

type SummaryResponse struct {
	Items         []SummaryItem    `json:"items"`
	NetByCurrency map[string]int64 `json:"net_by_currency"`
}

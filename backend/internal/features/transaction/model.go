package transaction

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DebtDirection string

const (
	DebtDirectionLend    DebtDirection = "LEND"
	DebtDirectionCollect DebtDirection = "COLLECT"
)

type DebtStatus string

const (
	DebtStatusPending   DebtStatus = "PENDING"
	DebtStatusCompleted DebtStatus = "COMPLETED"
)

// StringSlice is stored as a JSON array in a TEXT column so attachments
// need no extra dependency or join table.
type StringSlice []string

func (s StringSlice) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal([]string(s))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (s *StringSlice) Scan(src interface{}) error {
	if src == nil {
		*s = StringSlice{}
		return nil
	}
	var data []byte
	switch v := src.(type) {
	case string:
		data = []byte(v)
	case []byte:
		data = v
	default:
		*s = StringSlice{}
		return nil
	}
	if len(data) == 0 {
		*s = StringSlice{}
		return nil
	}
	var out []string
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	*s = out
	return nil
}

type Transaction struct {
	ID                   uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID               uuid.UUID      `gorm:"type:uuid;not null"`
	WalletID             uuid.UUID      `gorm:"type:uuid;not null"`
	CategoryID           uuid.UUID      `gorm:"type:uuid;not null"`
	Amount               int64          `gorm:"type:bigint;not null"`
	Note                 string         `gorm:"type:varchar(1000);not null;default:''"`
	OccurredAt           time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	ExcludeFromReport    bool           `gorm:"type:boolean;not null;default:false"`
	Attachments          StringSlice    `gorm:"type:text;not null;default:'[]'"`
	DebtDirection        *DebtDirection `gorm:"type:varchar(16);default:null"`
	DebtStatus           DebtStatus     `gorm:"type:varchar(16);not null;default:'COMPLETED'"`
	RelatedTransactionID *uuid.UUID     `gorm:"type:uuid;default:null"`
	CreatedAt            time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt            time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	DeletedAt            gorm.DeletedAt `gorm:"type:timestamptz;default:null"`
}

func (Transaction) TableName() string {
	return "transactions"
}

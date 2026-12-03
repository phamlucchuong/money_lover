package txcategory

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CategoryType string

const (
	CategoryTypeExpense CategoryType = "EXPENSE"
	CategoryTypeIncome  CategoryType = "INCOME"
	CategoryTypeDebt    CategoryType = "DEBT"
)

type Category struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID      uuid.UUID      `gorm:"type:uuid;not null"`
	Name        string         `gorm:"type:varchar(255);not null"`
	Type        CategoryType   `gorm:"type:varchar(32);not null"`
	Icon        string         `gorm:"type:varchar(64);not null;default:''"`
	Description string         `gorm:"type:varchar(500);not null;default:''"`
	ParentID    *uuid.UUID     `gorm:"type:uuid;default:null"`
	CreatedAt   time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt   time.Time      `gorm:"type:timestamptz;not null;default:now()"`
	DeletedAt   gorm.DeletedAt `gorm:"type:timestamptz;default:null"`
}

func (Category) TableName() string {
	return "transaction_categories"
}

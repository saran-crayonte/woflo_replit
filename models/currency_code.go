package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CurrencyCode represents a currency with its symbol
type CurrencyCode struct {
	ID       uuid.UUID `gorm:"primary_key" json:"id"`
	Currency string    `gorm:"type:varchar(50);not null" json:"currency"`
}

// TableName specifies the table name for the CurrencyCode model
func (CurrencyCode) TableName() string {
	return "currency_codes"
}

func (c *CurrencyCode) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}

// AddDefaultCurrencies adds default currency codes to the database
func AddDefaultCurrencies(db *gorm.DB) error {
	defaultCurrencies := []CurrencyCode{
		{Currency: "INR(₹)"},
		{Currency: "USD($)"},
		{Currency: "EUR(€)"},
		{Currency: "CNY(¥)"},
		{Currency: "MYR(RM)"},
		{Currency: "SGD(S$)"},
	}

	for _, currency := range defaultCurrencies {
		var existing CurrencyCode
		err := db.Where("currency = ?", currency.Currency).First(&existing).Error
		if err == gorm.ErrRecordNotFound {
			if err := db.Create(&currency).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}

	return nil
}

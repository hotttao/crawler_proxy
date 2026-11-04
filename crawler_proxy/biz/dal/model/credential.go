package model

import "time"

type Credential struct {
	ID      string `gorm:"type:uuid;primaryKey"`
	OwnerID string
	// The physical column is retained so existing encrypted records keep their AAD.
	BrowserID       string `gorm:"column:device_id;type:uuid"`
	Platform        string
	EncryptedCookie []byte
	Status          string
	UpdatedAt       time.Time
}

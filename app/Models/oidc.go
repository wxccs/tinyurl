package Models

import "time"

type OIDCState struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement"`
	StateHash string    `gorm:"uniqueIndex;size:64;not null"`
	UserID    *uint64   `gorm:"index"`
	ExpiresAt time.Time `gorm:"index;not null"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
}

type PendingKeycloakLink struct {
	ID              uint64    `gorm:"primaryKey;autoIncrement"`
	TokenHash       string    `gorm:"uniqueIndex;size:64;not null"`
	KeycloakSubject string    `gorm:"size:255;not null"`
	Username        string    `gorm:"size:64;not null"`
	ExpiresAt       time.Time `gorm:"index;not null"`
	CreatedAt       time.Time `gorm:"autoCreateTime"`
}

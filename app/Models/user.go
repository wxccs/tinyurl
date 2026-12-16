package Models

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID              uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Username        string    `gorm:"uniqueIndex;size:64;not null" json:"username"`
	PasswordHash    string    `gorm:"size:255;not null;default:''" json:"-"`
	KeycloakSubject *string   `gorm:"uniqueIndex;size:255" json:"-"`
	Banned          bool      `gorm:"not null;default:false" json:"banned"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`

	KeycloakLinked bool `gorm:"-" json:"keycloak_linked"`
	HasPassword    bool `gorm:"-" json:"has_password"`
}

func (u *User) SyncComputed() {
	u.KeycloakLinked = u.KeycloakSubject != nil
	u.HasPassword = u.PasswordHash != ""
}

func (u *User) AfterFind(*gorm.DB) error {
	u.SyncComputed()
	return nil
}

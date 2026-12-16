package Models

import (
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID                  uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Username            string     `gorm:"uniqueIndex;size:64;not null" json:"username"`
	PasswordHash        string     `gorm:"size:255;not null;default:''" json:"-"`
	Email               string     `gorm:"size:255;index" json:"email"`
	EmailVerified       bool       `gorm:"not null;default:false" json:"email_verified"`
	Language            string     `gorm:"size:16;not null;default:'en'" json:"language"`
	KeycloakSubject     *string    `gorm:"uniqueIndex;size:255" json:"-"`
	FailedLoginAttempts int        `gorm:"not null;default:0" json:"-"`
	LockedUntil         *time.Time `gorm:"index" json:"-"`
	Banned              bool       `gorm:"not null;default:false" json:"banned"`
	CreatedAt           time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"autoUpdateTime" json:"updated_at"`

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

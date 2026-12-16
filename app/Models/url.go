package Models

import "time"

type Url struct {
	ID          uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	ShortCode   string     `gorm:"uniqueIndex;size:20;not null" json:"short_code"`
	OriginalUrl string     `gorm:"type:varchar(2048);not null" json:"original_url"`
	UserID      *uint64    `gorm:"index" json:"user_id"`
	ExpiresAt   *time.Time `gorm:"index" json:"expires_at"`
	Banned      bool       `gorm:"not null;default:false" json:"banned"`
	CreatedAt   time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (u *Url) IsExpired(now time.Time) bool {
	return u.ExpiresAt != nil && !u.ExpiresAt.After(now)
}

package auth

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
)

var (
	ErrKeycloakSubjectEmpty    = errors.New("keycloak subject is required")
	ErrAlreadyLinked           = errors.New("account is already linked to another keycloak account")
	ErrLinkedToOtherAccount    = errors.New("keycloak account is already linked to another account")
	ErrNoLocalPasswordToUnlink = errors.New("cannot unlink keycloak-only account without a local password")
)

func LinkKeycloakAccount(db *gorm.DB, user *Models.User, subject string) error {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return ErrKeycloakSubjectEmpty
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		var current Models.User
		if err := tx.First(&current, user.ID).Error; err != nil {
			return err
		}
		if current.KeycloakSubject != nil {
			if *current.KeycloakSubject == subject {
				return nil
			}
			return ErrAlreadyLinked
		}

		var count int64
		if err := tx.Model(&Models.User{}).Where("keycloak_subject = ?", subject).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrLinkedToOtherAccount
		}

		if err := tx.Model(&current).Update("keycloak_subject", subject).Error; err != nil {
			return err
		}
		user.KeycloakSubject = &subject
		user.SyncComputed()
		return nil
	})
	return err
}

func UnlinkKeycloakAccount(db *gorm.DB, user *Models.User) error {
	var current Models.User
	if err := db.First(&current, user.ID).Error; err != nil {
		return err
	}
	if current.KeycloakSubject == nil {
		user.KeycloakSubject = nil
		user.SyncComputed()
		return nil
	}
	if current.PasswordHash == "" {
		return ErrNoLocalPasswordToUnlink
	}

	if err := db.Model(&current).Update("keycloak_subject", nil).Error; err != nil {
		return err
	}
	user.KeycloakSubject = nil
	user.SyncComputed()
	return nil
}

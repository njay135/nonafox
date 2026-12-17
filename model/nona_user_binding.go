package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// A dedicated namespace keeps RedFox identities separate from configurable OAuth providers.
type NonaUserBinding struct {
	ID           int64  `gorm:"primaryKey"`
	UserID       int    `gorm:"not null;uniqueIndex"`
	RedfoxUserID string `gorm:"type:varchar(32);not null;uniqueIndex"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func NonaSubject(userID int) (string, error) {
	var binding NonaUserBinding
	err := DB.Where("user_id = ?", userID).First(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return binding.RedfoxUserID, err
}

var ErrNonaRegistrationDisabled = errors.New("RedFox account creation is disabled.")

func FindOrCreateNonaUser(subject, displayName string, allowCreate bool) (*User, error) {
	var binding NonaUserBinding
	err := DB.Where("redfox_user_id = ?", subject).First(&binding).Error
	if err == nil {
		return boundNonaUser(binding.UserID, subject)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if !allowCreate {
		return nil, ErrNonaRegistrationDisabled
	}
	// Never claim a local account or recovery address based on unverified profile fields.
	user := &User{Username: "rf_" + common.GetRandomString(16), DisplayName: displayName, Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	if user.DisplayName == "" {
		user.DisplayName = user.Username
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := user.InsertWithTx(tx, 0); err != nil {
			return err
		}
		return tx.Create(&NonaUserBinding{UserID: user.Id, RedfoxUserID: subject}).Error
	})
	if err != nil {
		// A concurrent first login may have committed the binding. Never finalize the loser.
		if DB.Where("redfox_user_id = ?", subject).First(&binding).Error == nil {
			return boundNonaUser(binding.UserID, subject)
		}
		return nil, err
	}
	user.FinishInsert(0)
	return boundNonaUser(user.Id, subject)
}

func ChangeNonaBinding(identity AuthSessionIdentity, subject string, unlink bool, enabled AccountLoginMethods) error {
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := ValidateAuthSessionWithTx(tx, identity); err != nil {
			return err
		}
		binding := NonaUserBinding{UserID: identity.UserID, RedfoxUserID: subject}
		if unlink {
			var current User
			if err := tx.First(&current, identity.UserID).Error; err != nil {
				return err
			}
			if err := requireOtherLoginMethod(tx, &current, 0, enabled); err != nil {
				return err
			}
			result := tx.Where("user_id = ? AND redfox_user_id = ?", identity.UserID, subject).Delete(&NonaUserBinding{})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrAccountBindingChanged
			}
		} else {
			var count int64
			if err := tx.Model(&NonaUserBinding{}).Where("user_id = ? OR redfox_user_id = ?", identity.UserID, subject).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return ErrExternalIdentityAlreadyClaimed
			}
			if err := tx.Create(&binding).Error; err != nil {
				return err
			}
		}
		_, err := IncrementUserAuthVersionWithTx(tx, identity.UserID)
		return err
	})
	if err != nil {
		return err
	}
	return PublishUserAuthCache(identity.UserID)
}

// Read the auth version before rechecking membership. An unlink racing this
// login either removes the match or invalidates that version before issuance.
func boundNonaUser(userID int, subject string) (*User, error) {
	user, err := GetUserById(userID, false)
	if err != nil {
		return nil, err
	}
	current, err := NonaSubject(userID)
	if err != nil {
		return nil, err
	}
	if current != subject {
		return nil, ErrAccountBindingChanged
	}
	return user, nil
}

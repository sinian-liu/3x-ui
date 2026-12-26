package panel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sinian-liu/3x-ui/v3/internal/config"
	"github.com/sinian-liu/3x-ui/v3/internal/database"
	"github.com/sinian-liu/3x-ui/v3/internal/database/model"
	"github.com/sinian-liu/3x-ui/v3/internal/logger"
	"github.com/sinian-liu/3x-ui/v3/internal/util/crypto"
	ldaputil "github.com/sinian-liu/3x-ui/v3/internal/util/ldap"
	"github.com/sinian-liu/3x-ui/v3/internal/util/totp"
	"github.com/sinian-liu/3x-ui/v3/internal/web/service"
)

// UserService provides business logic for user management and authentication.
// It handles user creation, login, password management, and 2FA operations.
type UserService struct {
	settingService service.SettingService
}

// GetFirstUser retrieves the first user from the database.
// This is typically used for initial setup or when there's only one admin user.
func (s *UserService) GetFirstUser() (*model.User, error) {
	db := database.GetDB()

	user := &model.User{}
	err := db.Model(model.User{}).
		First(user).
		Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

// plainPasswordPath is where the panel password is also kept in plain text
// (mode 0600, beside the database) so the management menu can display it.
// The database itself still stores only the bcrypt hash.
func plainPasswordPath() string {
	return filepath.Join(config.GetDBFolderPath(), "panel-password.txt")
}

// RecordPlainPassword saves the plain-text panel password for display in
// the management menu. Best effort: a failure never blocks the change.
func (s *UserService) RecordPlainPassword(password string) {
	if password == "" {
		return
	}
	_ = os.MkdirAll(config.GetDBFolderPath(), 0o700)
	_ = os.WriteFile(plainPasswordPath(), []byte(password+"\n"), 0o600)
	_ = os.Chmod(plainPasswordPath(), 0o600)
}

// PlainPassword returns the recorded plain-text panel password, if any.
// It is empty for passwords set before this recording existed.
func (s *UserService) PlainPassword() string {
	data, err := os.ReadFile(plainPasswordPath())
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(data), "\r\n")
}

// HasDefaultCredential reports that nobody has chosen the login yet: a database
// holds no user before the first start, and an older one may still hold admin/admin.
func (s *UserService) HasDefaultCredential() (bool, error) {
	user, err := s.GetFirstUser()
	if database.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return user.Username == "admin" && crypto.CheckPasswordHash(user.Password, "admin"), nil
}

func (s *UserService) CheckUser(username string, password string, twoFactorCode string) (*model.User, error) {
	db := database.GetDB()

	user := &model.User{}

	err := db.Model(model.User{}).
		Where("username = ?", username).
		First(user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("invalid credentials")
	} else if err != nil {
		logger.Warning("check user err:", err)
		return nil, err
	}

	if !crypto.CheckPasswordHash(user.Password, password) {
		ldapEnabled, _ := s.settingService.GetLdapEnable()
		if !ldapEnabled {
			return nil, errors.New("invalid credentials")
		}

		host, _ := s.settingService.GetLdapHost()
		port, _ := s.settingService.GetLdapPort()
		useTLS, _ := s.settingService.GetLdapUseTLS()
		skipVerify, _ := s.settingService.GetLdapInsecureSkipVerify()
		bindDN, _ := s.settingService.GetLdapBindDN()
		ldapPass, _ := s.settingService.GetLdapPassword()
		baseDN, _ := s.settingService.GetLdapBaseDN()
		userFilter, _ := s.settingService.GetLdapUserFilter()
		userAttr, _ := s.settingService.GetLdapUserAttr()

		cfg := ldaputil.Config{
			Host:               host,
			Port:               port,
			UseTLS:             useTLS,
			InsecureSkipVerify: skipVerify,
			BindDN:             bindDN,
			Password:           ldapPass,
			BaseDN:             baseDN,
			UserFilter:         userFilter,
			UserAttr:           userAttr,
		}
		ok, err := ldaputil.AuthenticateUser(cfg, username, password)
		if err != nil || !ok {
			return nil, errors.New("invalid credentials")
		}
	}

	twoFactorEnable, err := s.settingService.GetTwoFactorEnable()
	if err != nil {
		logger.Warning("check two factor err:", err)
		return nil, err
	}

	if twoFactorEnable {
		twoFactorToken, err := s.settingService.GetTwoFactorToken()
		if err != nil {
			logger.Warning("check two factor token err:", err)
			return nil, err
		}

		if !totp.VerifyWithSkew(twoFactorToken, twoFactorCode, time.Now()) {
			return nil, errors.New("invalid 2fa code")
		}
	}

	return user, nil
}

func (s *UserService) BumpLoginEpoch() error {
	db := database.GetDB()
	return db.Model(model.User{}).
		Where("1 = 1").
		Update("login_epoch", gorm.Expr("login_epoch + 1")).
		Error
}

var ErrUserEpochConflict = errors.New("user session epoch changed; please sign in again")

// UpdateUserWithEpoch commits credentials and their 2FA reset only at the
// authenticated epoch, returning the epoch created by this write.
func (s *UserService) UpdateUserWithEpoch(id int, expectedEpoch int64, username, password string) (int64, error) {
	if len(username) > MaxUsernameLength {
		return 0, fmt.Errorf("username can not be longer than %d bytes", MaxUsernameLength)
	}
	if username == "" || password == "" {
		return 0, errors.New("username and password must not be empty")
	}
	db := database.GetDB()
	hashedPassword, err := crypto.HashPasswordAsBcrypt(password)
	if err != nil {
		return 0, err
	}

	nextEpoch := expectedEpoch + 1
	err = db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(model.User{}).
			Where("id = ? AND login_epoch = ?", id, expectedEpoch).
			Updates(map[string]any{
				"username":    username,
				"password":    hashedPassword,
				"login_epoch": nextEpoch,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrUserEpochConflict
		}
		return s.settingService.ResetTwoFactorOnCredentialUpdate(tx)
	})
	if err != nil {
		return 0, err
	}
	service.InvalidateSettingKey("twoFactorEnable")
	service.InvalidateSettingKey("twoFactorToken")
	s.RecordPlainPassword(password)
	return nextEpoch, nil
}

func (s *UserService) UpdateFirstUser(username string, password string) error {
	if username == "" {
		return errors.New("username can not be empty")
	} else if len(username) > MaxUsernameLength {
		return fmt.Errorf("username can not be longer than %d bytes", MaxUsernameLength)
	} else if password == "" {
		return errors.New("password can not be empty")
	}
	hashedPassword, er := crypto.HashPasswordAsBcrypt(password)

	if er != nil {
		return er
	}

	db := database.GetDB()
	user := &model.User{}
	err := db.Model(model.User{}).First(user).Error
	if database.IsNotFound(err) {
		user.Username = username
		user.Password = hashedPassword
		if err := db.Model(model.User{}).Create(user).Error; err != nil {
			return err
		}
		s.RecordPlainPassword(password)
		return nil
	} else if err != nil {
		return err
	}
	user.Username = username
	user.Password = hashedPassword
	user.LoginEpoch++
	if err := db.Save(user).Error; err != nil {
		return err
	}
	s.RecordPlainPassword(password)
	return nil
}

// MaxUsernameLength bounds a panel username: the login route refuses longer names before
// logging or recording them, so no stored name may exceed it.
const MaxUsernameLength = 256

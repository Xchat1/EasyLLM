package storage

import (
	"easyllm/internal/models"
	"time"

	"gorm.io/gorm"
)

type KiroStorage struct {
	db *gorm.DB
}

func NewKiroStorage(db *gorm.DB) *KiroStorage {
	return &KiroStorage{db: db}
}

func (s *KiroStorage) Save(account *models.KiroAccount) error {
	account.UpdatedAt = time.Now()
	if account.CreatedAt.IsZero() {
		account.CreatedAt = account.UpdatedAt
	}
	return s.db.Save(account).Error
}

func (s *KiroStorage) List() ([]models.KiroAccount, error) {
	var list []models.KiroAccount
	return list, s.db.Order("active desc, created_at desc").Find(&list).Error
}

func (s *KiroStorage) Get(id string) (*models.KiroAccount, error) {
	var a models.KiroAccount
	if err := s.db.Where("id = ?", id).First(&a).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *KiroStorage) GetByEmail(email string) (*models.KiroAccount, error) {
	var a models.KiroAccount
	if err := s.db.Where("email = ?", email).First(&a).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *KiroStorage) GetActive() (*models.KiroAccount, error) {
	var a models.KiroAccount
	if err := s.db.Where("active = ?", true).First(&a).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *KiroStorage) Delete(id string) error {
	res := s.db.Where("id = ?", id).Delete(&models.KiroAccount{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *KiroStorage) DeleteMany(ids []string) error {
	return s.db.Where("id IN ?", ids).Delete(&models.KiroAccount{}).Error
}

// SetActive sets one account as active, clearing active from all other accounts.
func (s *KiroStorage) SetActive(id string) error {
	var account models.KiroAccount
	if err := s.db.Select("id").Where("id = ?", id).First(&account).Error; err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.KiroAccount{}).Where("1 = 1").Update("active", false).Error; err != nil {
			return err
		}
		return tx.Model(&models.KiroAccount{}).Where("id = ?", id).Update("active", true).Error
	})
}

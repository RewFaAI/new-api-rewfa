package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// EntitlementRedemption records one successful quota redemption submitted via
// POST /v1/entitlements/redeem. The composite unique index
// (user_id, idempotency_key) guarantees a retried request never deducts the
// user's quota twice.
type EntitlementRedemption struct {
	Id             int    `json:"id" gorm:"primaryKey;autoIncrement"`
	UserId         int    `json:"user_id" gorm:"not null;uniqueIndex:uni_entitlement_redemptions_user_key,priority:1"`
	TokenId        int    `json:"token_id" gorm:"not null;default:0"`
	IdempotencyKey string `json:"idempotency_key" gorm:"type:varchar(128);not null;uniqueIndex:uni_entitlement_redemptions_user_key,priority:2"`
	Amount         int    `json:"amount" gorm:"not null"`
	BalanceBefore  int    `json:"balance_before" gorm:"not null"`
	BalanceAfter   int    `json:"balance_after" gorm:"not null"`
	Reason         string `json:"reason" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      int64  `json:"created_at" gorm:"bigint;index"`
}

func (EntitlementRedemption) TableName() string {
	return "entitlement_redemptions"
}

var (
	ErrEntitlementInsufficientQuota = errors.New("entitlement: insufficient quota")
	ErrEntitlementKeyConflict       = errors.New("entitlement: idempotency key conflict")
)

func GetEntitlementRedemption(userId int, idempotencyKey string) (*EntitlementRedemption, error) {
	var rec EntitlementRedemption
	err := DB.Where("user_id = ? AND idempotency_key = ?", userId, idempotencyKey).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// RedeemEntitlement atomically deducts quota from the user's real wallet
// (users.quota) and stores a redemption record. The second return value is
// true when an existing redemption for (userId, idempotencyKey) is replayed
// and no quota was deducted.
func RedeemEntitlement(userId int, tokenId int, idempotencyKey string, amount int, reason string) (*EntitlementRedemption, bool, error) {
	var out *EntitlementRedemption
	replayed := false

	err := DB.Transaction(func(tx *gorm.DB) error {
		var existing EntitlementRedemption
		err := tx.Where("user_id = ? AND idempotency_key = ?", userId, idempotencyKey).First(&existing).Error
		if err == nil {
			if existing.Amount != amount {
				return ErrEntitlementKeyConflict
			}
			out = &existing
			replayed = true
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// Atomic conditional deduction: concurrent requests can never
		// overdraw the wallet (same guard as reserveUserQuotaDB).
		res := tx.Model(&User{}).
			Where("id = ? AND quota >= ?", userId, amount).
			Update("quota", gorm.Expr("quota - ?", amount))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrEntitlementInsufficientQuota
		}

		var user User
		if err := tx.Select("quota").Where("id = ?", userId).Take(&user).Error; err != nil {
			return err
		}

		rec := EntitlementRedemption{
			UserId:         userId,
			TokenId:        tokenId,
			IdempotencyKey: idempotencyKey,
			Amount:         amount,
			BalanceBefore:  user.Quota + amount,
			BalanceAfter:   user.Quota,
			Reason:         reason,
			CreatedAt:      common.GetTimestamp(),
		}
		if err := tx.Create(&rec).Error; err != nil {
			return err
		}
		out = &rec
		return nil
	})
	if err != nil {
		// A concurrent request may have inserted the same idempotency key and
		// own the deduction: this transaction rolled back, so replay that record.
		if existing, findErr := GetEntitlementRedemption(userId, idempotencyKey); findErr == nil && existing != nil {
			if existing.Amount != amount {
				return nil, false, ErrEntitlementKeyConflict
			}
			return existing, true, nil
		}
		return nil, false, err
	}
	return out, replayed, nil
}

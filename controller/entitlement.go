package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type entitlementRedeemRequest struct {
	Amount         int    `json:"amount"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

func writeEntitlementError(c *gin.Context, status int, code string, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": message,
			"type":    "invalid_request_error",
			"code":    code,
		},
	})
}

// GetEntitlements returns the real quota balance of the user that owns the
// calling API token. All values are read from the database (no demo fallback).
func GetEntitlements(c *gin.Context) {
	userId := c.GetInt("id")
	tokenId := c.GetInt("token_id")

	quota, err := model.GetUserQuota(userId, true)
	if err != nil {
		writeEntitlementError(c, http.StatusInternalServerError, "database_error", "failed to read user quota")
		return
	}
	usedQuota, err := model.GetUserUsedQuota(userId)
	if err != nil {
		writeEntitlementError(c, http.StatusInternalServerError, "database_error", "failed to read user used quota")
		return
	}
	username, _ := model.GetUsernameById(userId, true)
	group, _ := model.GetUserGroup(userId, true)

	resp := gin.H{
		"object":     "entitlements",
		"user_id":    userId,
		"username":   username,
		"group":      group,
		"balance":    quota,
		"quota":      quota,
		"used_quota": usedQuota,
	}
	if token, err := model.GetTokenById(tokenId); err == nil && token != nil {
		resp["token"] = gin.H{
			"id":              token.Id,
			"name":            token.Name,
			"remain_quota":    token.RemainQuota,
			"unlimited_quota": token.UnlimitedQuota,
			"used_quota":      token.UsedQuota,
		}
	}
	c.JSON(http.StatusOK, resp)
}

// RedeemEntitlement deducts amount quota from the calling user's real
// balance. An idempotency key (Idempotency-Key header or idempotency_key body
// field) is required; replaying the same key never deducts twice.
func RedeemEntitlement(c *gin.Context) {
	userId := c.GetInt("id")
	tokenId := c.GetInt("token_id")

	var req entitlementRedeemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeEntitlementError(c, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
		return
	}
	if req.Amount <= 0 || req.Amount > 2147483647 {
		writeEntitlementError(c, http.StatusBadRequest, "invalid_amount", "amount must be a positive integer")
		return
	}

	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	bodyKey := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		key = bodyKey
	} else if bodyKey != "" && bodyKey != key {
		writeEntitlementError(c, http.StatusBadRequest, "idempotency_key_mismatch", "Idempotency-Key header and idempotency_key body differ")
		return
	}
	if key == "" {
		writeEntitlementError(c, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key header or idempotency_key body field is required")
		return
	}
	if len(key) > 128 {
		writeEntitlementError(c, http.StatusBadRequest, "invalid_idempotency_key", "idempotency key must be at most 128 characters")
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 255 {
		writeEntitlementError(c, http.StatusBadRequest, "invalid_reason", "reason must be at most 255 characters")
		return
	}

	rec, replayed, err := model.RedeemEntitlement(userId, tokenId, key, req.Amount, reason)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrEntitlementInsufficientQuota):
			writeEntitlementError(c, http.StatusPaymentRequired, "insufficient_quota", "insufficient quota balance")
		case errors.Is(err, model.ErrEntitlementKeyConflict):
			writeEntitlementError(c, http.StatusConflict, "idempotency_key_conflict", "idempotency key was already used with a different amount")
		default:
			writeEntitlementError(c, http.StatusInternalServerError, "database_error", "failed to redeem entitlement")
		}
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"object":          "entitlement.redemption",
		"id":              rec.Id,
		"idempotency_key": rec.IdempotencyKey,
		"user_id":         rec.UserId,
		"token_id":        rec.TokenId,
		"amount":          rec.Amount,
		"balance":         rec.BalanceAfter,
		"balance_before":  rec.BalanceBefore,
		"balance_after":   rec.BalanceAfter,
		"reason":          rec.Reason,
		"created_at":      rec.CreatedAt,
		"replayed":        replayed,
	})
}

package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestValidateTopUpAmountRangeAndPrecision(t *testing.T) {
	oldMinTopUp := operation_setting.MinTopUp
	operation_setting.MinTopUp = 100
	t.Cleanup(func() { operation_setting.MinTopUp = oldMinTopUp })

	cases := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{"below minimum", "99", "Top-up amount cannot be less than 100"},
		{"minimum", "100", ""},
		{"one decimal", "100.5", ""},
		{"two decimals", "100.55", ""},
		{"three decimals", "100.555", "Top-up amount can have at most 2 decimal places"},
		{"trailing three decimals", "100.500", "Top-up amount can have at most 2 decimal places"},
		{"maximum", "10000", ""},
		{"above maximum", "10000.01", "Top-up amount cannot exceed 10000"},
		{"above maximum integer", "10001", "Top-up amount cannot exceed 10000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			amount, err := parseTopUpAmount(json.RawMessage(tc.raw))
			require.NoError(t, err)
			err = validateTopUpAmount(amount)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.wantErr)
		})
	}
	for _, raw := range []string{"", "null", "\"100\"", "true", "{", "NaN"} {
		_, err := parseTopUpAmount(json.RawMessage(raw))
		require.Error(t, err, raw)
	}
}

func TestRequestAmountDecimalsAndLimits(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldMinTopUp := operation_setting.MinTopUp
	oldPrice := operation_setting.Price
	oldDB := model.DB

	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.MinTopUp = 100
	operation_setting.Price = 7.3

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&model.User{}))
	model.DB = db

	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		operation_setting.MinTopUp = oldMinTopUp
		operation_setting.Price = oldPrice
		model.DB = oldDB
		if sqlDB, err := db.DB(); err == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	require.NoError(t, model.DB.Create(&model.User{
		Id:       42,
		Username: "topup_amount_user",
		Quota:    0,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)

	gin.SetMode(gin.TestMode)
	post := func(body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Set("id", 42)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/api/user/amount", strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		RequestAmount(ctx)
		return recorder
	}

	cases := []struct {
		name     string
		body     string
		wantCode int
		wantData string
	}{
		{"below minimum", `{"amount":99}`, http.StatusBadRequest, "Top-up amount cannot be less than 100"},
		{"integer 100", `{"amount":100}`, http.StatusOK, "100.00"},
		{"one decimal", `{"amount":100.5}`, http.StatusOK, "100.50"},
		{"two decimals", `{"amount":100.55}`, http.StatusOK, "100.55"},
		{"maximum", `{"amount":10000}`, http.StatusOK, "10000.00"},
		{"above maximum", `{"amount":10001}`, http.StatusBadRequest, "Top-up amount cannot exceed 10000"},
		{"above maximum decimal", `{"amount":10000.01}`, http.StatusBadRequest, "Top-up amount cannot exceed 10000"},
		{"three decimals", `{"amount":100.555}`, http.StatusBadRequest, "Top-up amount can have at most 2 decimal places"},
		{"quoted amount", `{"amount":"100"}`, http.StatusBadRequest, "Invalid parameters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(tc.body)
			assert.Equal(t, tc.wantCode, rec.Code)
			if tc.wantCode == http.StatusOK {
				assert.JSONEq(t, `{"message":"success","data":"`+tc.wantData+`"}`, rec.Body.String())
				return
			}
			var payload map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
			assert.Equal(t, "error", payload["message"])
			assert.Equal(t, tc.wantData, payload["data"])
		})
	}
}

func TestCNYTopUpSemantics(t *testing.T) {
	oldQuotaPerUnit := common.QuotaPerUnit
	oldDisplayType := operation_setting.GetGeneralSetting().QuotaDisplayType
	oldMinTopUp := operation_setting.MinTopUp
	oldPrice := operation_setting.Price
	oldRate := operation_setting.USDExchangeRate
	t.Cleanup(func() {
		common.QuotaPerUnit = oldQuotaPerUnit
		operation_setting.GetGeneralSetting().QuotaDisplayType = oldDisplayType
		operation_setting.MinTopUp = oldMinTopUp
		operation_setting.Price = oldPrice
		operation_setting.USDExchangeRate = oldRate
	})
	common.QuotaPerUnit = 500000
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.MinTopUp = 100
	operation_setting.Price = 7.3
	operation_setting.USDExchangeRate = 7.3

	amount := decimal.NewFromInt(100)
	if got := getPayMoneyDecimal(amount, "default"); got != 100 {
		t.Fatalf("CNY amount 100 pay money = %v, want 100", got)
	}
	quota, err := getTopUpQuotaFromDecimal(amount)
	require.NoError(t, err)
	assert.Equal(t, 6849315, quota)
	// 到账余额展示 = quota / QuotaPerUnit * USDExchangeRate -> ¥100.00
	shown := decimal.NewFromInt(int64(quota)).
		Div(decimal.NewFromFloat(common.QuotaPerUnit)).
		Mul(decimal.NewFromFloat(operation_setting.USDExchangeRate)).
		Round(2)
	assert.True(t, shown.Equal(decimal.NewFromInt(100)), "shown balance = %s", shown)
}

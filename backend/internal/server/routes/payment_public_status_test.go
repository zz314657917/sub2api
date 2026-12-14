//go:build unit

package routes

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"
)

func TestRegisteredPublicOrderVerifyDistinguishesPaidUSDTFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := sql.Open("sqlite", "file:payment_public_status_route?mode=memory&cache=shared")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	user, err := client.User.Create().SetEmail("public-status@example.com").SetPasswordHash("hash").SetUsername("public-status").Save(context.Background())
	require.NoError(t, err)
	for _, tc := range []struct {
		orderNo string
		method  string
		paidAt  bool
		paid    bool
		failed  bool
	}{
		{orderNo: "public-usdt-paid-failed", method: payment.TypeUSDT, paidAt: true, paid: true, failed: true},
		{orderNo: "public-alipay-unpaid-failed", method: payment.TypeAlipay, paid: false, failed: false},
	} {
		builder := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail(user.Email).SetUserName(user.Username).
			SetAmount(88).SetPayAmount(90.64).SetFeeRate(0.03).SetRechargeCode("RC-" + tc.orderNo).
			SetOutTradeNo(tc.orderNo).SetPaymentType(tc.method).SetPaymentTradeNo("trade-" + tc.orderNo).
			SetOrderType(payment.OrderTypeBalance).SetStatus(service.OrderStatusFailed).
			SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("localhost").SetSrcHost("merchant.example")
		if tc.paidAt {
			builder.SetPaidAt(time.Now())
		}
		_, err := builder.Save(context.Background())
		require.NoError(t, err)
	}
	paymentSvc := service.NewPaymentService(client, payment.NewRegistry(), nil, nil, nil, nil, nil, nil, nil)
	paymentHandler := handler.NewPaymentHandler(paymentSvc, nil, nil)
	router := gin.New()
	RegisterPaymentRoutes(router.Group("/api/v1"), paymentHandler, nil, nil,
		func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() },
		func(c *gin.Context) { c.Next() }, nil)
	for _, tc := range []struct {
		orderNo string
		paid    bool
		failed  bool
	}{
		{orderNo: "public-usdt-paid-failed", paid: true, failed: true},
		{orderNo: "public-alipay-unpaid-failed", paid: false, failed: false},
	} {
		recorder := httptest.NewRecorder()
		body, err := json.Marshal(map[string]string{"out_trade_no": tc.orderNo})
		require.NoError(t, err)
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/payment/public/orders/verify", bytes.NewReader(body)))
		require.Equal(t, http.StatusOK, recorder.Code)
		var response struct {
			Data struct {
				Paid              bool `json:"paid"`
				FulfillmentFailed bool `json:"fulfillment_failed"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
		require.Equal(t, tc.paid, response.Data.Paid)
		require.Equal(t, tc.failed, response.Data.FulfillmentFailed)
	}
}

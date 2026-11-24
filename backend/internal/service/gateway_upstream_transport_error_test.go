package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type networkTransportRepo struct {
	AccountRepository
	calls       int
	id          int64
	until       time.Time
	reason      string
	contextErr  error
	hasDeadline bool
	writeErr    error
}

func (r *networkTransportRepo) SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error {
	r.calls++
	r.id, r.until, r.reason = id, until, reason
	r.contextErr = ctx.Err()
	_, r.hasDeadline = ctx.Deadline()
	return r.writeErr
}

type networkTransportBody struct{ closes int }

func (*networkTransportBody) Read([]byte) (int, error) { return 0, io.EOF }
func (b *networkTransportBody) Close() error           { b.closes++; return nil }

type networkTransportHTTP struct {
	calls        int
	err          error
	bodies       []*networkTransportBody
	beforeReturn func()
	lastReq      *http.Request
}

func (u *networkTransportHTTP) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	u.lastReq = req
	if u.beforeReturn != nil {
		u.beforeReturn()
	}
	b := &networkTransportBody{}
	u.bodies = append(u.bodies, b)
	return &http.Response{Body: b, Header: make(http.Header)}, u.err
}
func (u *networkTransportHTTP) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, id, concurrency)
}

func networkTransportContext(ctx context.Context) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
	return c, rec
}

func requireNetworkTransportFailover(t *testing.T, err error, body []byte) {
	t.Helper()
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, http.StatusBadGateway, failover.StatusCode)
	require.Equal(t, string(body), string(failover.ResponseBody))
	require.False(t, failover.RetryableOnSameAccount)
}

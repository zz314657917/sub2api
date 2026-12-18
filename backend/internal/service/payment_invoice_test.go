package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestPaymentInvoiceSummaryUsesCNYBalancePaidAmountMinusRefundsAndReserved(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	svc := &PaymentService{entClient: client}
	user := createInvoiceTestUser(t, ctx, client, "summary")

	createInvoiceTestOrder(t, ctx, client, invoiceTestOrderInput{
		userID: user.ID, outTradeNo: "invoice-summary-completed", amount: 100, payAmount: 103,
		status: OrderStatusCompleted, orderType: payment.OrderTypeBalance,
	})
	createInvoiceTestOrder(t, ctx, client, invoiceTestOrderInput{
		userID: user.ID, outTradeNo: "invoice-summary-partial", amount: 100, payAmount: 103,
		refundAmount: 50, status: OrderStatusPartiallyRefunded, orderType: payment.OrderTypeBalance,
	})
	createInvoiceTestOrder(t, ctx, client, invoiceTestOrderInput{
		userID: user.ID, outTradeNo: "invoice-summary-subscription", amount: 99, payAmount: 99,
		status: OrderStatusCompleted, orderType: payment.OrderTypeSubscription,
	})
	createInvoiceTestOrder(t, ctx, client, invoiceTestOrderInput{
		userID: user.ID, outTradeNo: "invoice-summary-usd", amount: 10, payAmount: 10,
		status: OrderStatusCompleted, orderType: payment.OrderTypeBalance, currency: "USD",
	})
	createInvoiceTestInvoice(t, ctx, client, user.ID, 20, InvoiceStatusPending)
	createInvoiceTestInvoice(t, ctx, client, user.ID, 5, InvoiceStatusRejected)
	createInvoiceTestInvoice(t, ctx, client, user.ID, 10, InvoiceStatusIssued)

	got, err := svc.GetInvoiceSummary(ctx, user.ID)

	require.NoError(t, err)
	require.Equal(t, defaultInvoiceCurrency, got.Currency)
	require.Equal(t, 154.5, got.EligibleAmount)
	require.Equal(t, 30.0, got.RequestedAmount)
	require.Equal(t, 124.5, got.AvailableAmount)
}

func TestPaymentInvoiceCreateRejectsInvalidAndExcessAmount(t *testing.T) {
	ctx := context.Background()
	f := newInvoiceSubmissionFixture(t)
	for _, tc := range []struct {
		amount      float64
		invoiceType string
		reason      string
	}{
		{0, InvoiceTypeVATGeneral, "INVALID_INVOICE_AMOUNT"},
		{99.99, InvoiceTypeVATGeneral, "INVALID_INVOICE_AMOUNT"},
		{99.999, InvoiceTypeVATSpecial, "INVALID_INVOICE_AMOUNT"},
		{100, "bad", "INVALID_INVOICE_TYPE"},
		{101, InvoiceTypeVATGeneral, "INVOICE_AMOUNT_EXCEEDED"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			input := f.input
			input.Amount, input.InvoiceType = tc.amount, tc.invoiceType
			_, err := f.svc.CreateInvoiceRequest(ctx, input)
			require.Equal(t, tc.reason, infraerrors.Reason(err))
			f.requireNoSubmission(t)
		})
	}
}

func TestPaymentInvoiceCreateNotifiesPrimaryAdmin(t *testing.T) {
	ctx := context.Background()
	f := newInvoiceSubmissionFixture(t)
	item, err := f.svc.CreateInvoiceRequest(ctx, f.input)
	require.NoError(t, err)
	require.Equal(t, 100.0, item.Amount)
	require.Equal(t, InvoiceStatusPending, item.Status)
	require.Equal(t, InvoiceTypeVATSpecial, item.InvoiceType)
	f.requireCommitted(t, item.ID)

	// The loopback receiver only counts messages. The delivery receipt identifies
	// both the event and its recipient; together they rule out extra recipients.
	require.Equal(t, 1, f.users.lookups)
	require.Equal(t, int64(1), f.smtp.messageCount())
	key := notificationEmailDeliveryKey(NotificationEmailEventInvoiceRequestSubmitted, "invoice_request", strconv.FormatInt(item.ID, 10), f.users.admin.Email, "")
	receipt, err := f.settings.GetValue(ctx, key)
	require.NoError(t, err)
	require.NotEmpty(t, receipt)
}

func TestPaymentInvoiceCreateNotificationFailureKeepsSubmission(t *testing.T) {
	for _, failure := range []string{"admin lookup", "email delivery"} {
		t.Run(failure, func(t *testing.T) {
			f := newInvoiceSubmissionFixture(t)
			failedSMTP := &invoiceUnavailableSMTPSettings{SettingRepository: f.settings}
			if failure == "admin lookup" {
				f.users.err = errors.New("admin lookup failed")
			} else {
				f.svc.notificationEmailService = NewNotificationEmailService(f.settings, NewEmailService(failedSMTP, nil))
			}
			item, err := f.svc.CreateInvoiceRequest(context.Background(), f.input)
			require.NoError(t, err)
			f.requireCommitted(t, item.ID)
			require.Equal(t, 1, f.users.lookups)
			if failure == "email delivery" {
				require.Equal(t, 1, failedSMTP.attempts, "submission must attempt delivery even though SMTP fails")
			}
			require.Zero(t, f.smtp.messageCount())
		})
	}
}

// This repo is used only by the email transport, not by notification templates.
// Failing its SMTP config read exercises Send's error path before any network I/O.
type invoiceUnavailableSMTPSettings struct {
	SettingRepository
	attempts int
}

func (r *invoiceUnavailableSMTPSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	r.attempts++
	return nil, errors.New("SMTP settings unavailable")
}

func TestPaymentInvoiceCreateRequiresTicketAndRollsBackOnTicketError(t *testing.T) {
	for _, failure := range []string{"missing service", "ticket insert"} {
		t.Run(failure, func(t *testing.T) {
			f := newInvoiceSubmissionFixture(t)
			ticketErr := errors.New("ticket insert failed")
			if failure == "missing service" {
				f.svc.ticketSvc = nil
			} else {
				f.svc.ticketSvc = NewTicketService(&invoiceFailingTicketRepo{fakeTicketRepo: f.tickets, t: t, err: ticketErr})
			}
			_, err := f.svc.CreateInvoiceRequest(context.Background(), f.input)
			require.Error(t, err)
			if failure == "ticket insert" {
				require.ErrorIs(t, err, ticketErr)
			}
			f.requireNoSubmission(t)
		})
	}
}

type invoiceFailingTicketRepo struct {
	*fakeTicketRepo
	t   *testing.T
	err error
}

func (r *invoiceFailingTicketRepo) CreateTicketWithMessage(ctx context.Context, userID int64, title, content string) (*SupportTicket, error) {
	tx := dbent.TxFromContext(ctx)
	require.NotNil(r.t, tx, "ticket creation must participate in the invoice transaction")
	invoice, err := tx.InvoiceRequest.Query().Only(ctx)
	require.NoError(r.t, err)
	require.Equal(r.t, userID, invoice.UserID)
	return nil, r.err
}

type invoiceAdminRepo struct {
	*groupBuyUserRepoStub
	admin   *User
	err     error
	lookups int
}

func (r *invoiceAdminRepo) GetFirstAdmin(context.Context) (*User, error) {
	r.lookups++
	if r.err != nil {
		return nil, r.err
	}
	return r.admin, nil
}

type invoiceSubmissionFixture struct {
	svc      *PaymentService
	input    InvoiceRequestCreateInput
	tickets  *fakeTicketRepo
	users    *invoiceAdminRepo
	smtp     *notificationEmailTestSMTPServer
	settings *notificationEmailMemorySettingRepo
}

func newInvoiceSubmissionFixture(t *testing.T) *invoiceSubmissionFixture {
	t.Helper()
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	user := createInvoiceTestUser(t, ctx, client, "submitter")
	createInvoiceTestOrder(t, ctx, client, invoiceTestOrderInput{
		userID: user.ID, outTradeNo: "invoice-create-completed", amount: 100, payAmount: 100,
	})
	users := &invoiceAdminRepo{
		groupBuyUserRepoStub: &groupBuyUserRepoStub{users: map[int64]*User{user.ID: {ID: user.ID, Email: user.Email}}},
		admin:                &User{ID: user.ID + 1, Email: "primary-admin@example.com", Role: RoleAdmin, Status: StatusActive},
	}
	tickets := newFakeTicketRepo()
	settings := newNotificationEmailMemorySettingRepo()
	smtp := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, smtp.settings()))
	return &invoiceSubmissionFixture{
		svc: &PaymentService{
			entClient: client, userRepo: users, ticketSvc: NewTicketService(tickets),
			notificationEmailService: NewNotificationEmailService(settings, NewEmailService(settings, nil)),
		},
		input: InvoiceRequestCreateInput{
			UserID: user.ID, Amount: 100, InvoiceType: InvoiceTypeVATSpecial, Title: "ACME", TaxNumber: "TAX", Remark: "remark",
		},
		tickets: tickets, users: users, smtp: smtp, settings: settings,
	}
}

func (f *invoiceSubmissionFixture) requireNoSubmission(t *testing.T) {
	t.Helper()
	count, err := f.svc.entClient.InvoiceRequest.Query().Count(context.Background())
	require.NoError(t, err)
	require.Zero(t, count)
	require.Empty(t, f.tickets.tickets)
	require.Empty(t, f.tickets.messages)
	require.Zero(t, f.smtp.messageCount())
}

func (f *invoiceSubmissionFixture) requireCommitted(t *testing.T, requestID int64) {
	t.Helper()
	invoice, err := f.svc.entClient.InvoiceRequest.Query().Only(context.Background())
	require.NoError(t, err)
	require.Equal(t, requestID, invoice.ID)
	require.Equal(t, InvoiceStatusPending, invoice.Status)
	require.Len(t, f.tickets.tickets, 1)
	for _, ticket := range f.tickets.tickets {
		require.Equal(t, f.input.UserID, ticket.UserID)
		require.Equal(t, TicketTypeSupport, ticket.TicketType)
		require.Equal(t, TicketStatusPendingAdmin, ticket.Status)
		require.Equal(t, 1, ticket.AdminUnreadCount)
		require.Zero(t, ticket.UserUnreadCount)
		messages := f.tickets.messages[ticket.ID]
		require.Len(t, messages, 1)
		require.Equal(t, TicketSenderUser, messages[0].SenderType)
	}
}

func TestPaymentInvoiceDownloadRequiresOwnerIssuedAndFile(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	svc := &PaymentService{entClient: client}
	user := createInvoiceTestUser(t, ctx, client, "download-owner")
	other := createInvoiceTestUser(t, ctx, client, "download-other")
	req := createInvoiceTestInvoice(t, ctx, client, user.ID, 10, InvoiceStatusApproved)

	_, err := svc.GetInvoiceDownload(ctx, user.ID, req.ID)
	require.Equal(t, "INVOICE_NOT_ISSUED", infraerrors.Reason(err))

	issued, err := svc.AdminIssueInvoiceRequest(ctx, req.ID, InvoiceAdminIssueInput{
		AdminID: 1, FileName: "invoice.pdf", ContentType: "application/pdf", Reader: bytes.NewReader([]byte("%PDF-test")),
	})
	require.NoError(t, err)
	require.True(t, issued.Downloadable)
	require.True(t, issued.Claimable)
	require.Nil(t, issued.DownloadedAt)
	require.Equal(t, 0, issued.DownloadCount)

	claimSummary, err := svc.GetInvoiceClaimSummary(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, 1, claimSummary.ClaimableCount)

	_, err = svc.GetInvoiceDownload(ctx, other.ID, req.ID)
	require.Equal(t, "FORBIDDEN", infraerrors.Reason(err))

	file, err := svc.GetInvoiceDownload(ctx, user.ID, req.ID)
	require.NoError(t, err)
	require.Equal(t, "invoice.pdf", file.FileName)
	require.Equal(t, "application/pdf", file.ContentType)
	require.Equal(t, int64(9), file.Size)
	require.FileExists(t, file.Path)
	require.Contains(t, filepath.ToSlash(file.Path), "/invoices/")

	downloaded, err := client.InvoiceRequest.Get(ctx, req.ID)
	require.NoError(t, err)
	require.NotNil(t, downloaded.DownloadedAt)
	require.Equal(t, 1, downloaded.DownloadCount)
	firstDownloadedAt := *downloaded.DownloadedAt

	claimSummary, err = svc.GetInvoiceClaimSummary(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, 0, claimSummary.ClaimableCount)

	_, err = svc.GetInvoiceDownload(ctx, user.ID, req.ID)
	require.NoError(t, err)
	downloadedAgain, err := client.InvoiceRequest.Get(ctx, req.ID)
	require.NoError(t, err)
	require.NotNil(t, downloadedAgain.DownloadedAt)
	require.Equal(t, firstDownloadedAt, *downloadedAgain.DownloadedAt)
	require.Equal(t, 2, downloadedAgain.DownloadCount)
}

func TestPaymentInvoiceIssueCreatesSystemTicketNotification(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	t.Setenv("DATA_DIR", t.TempDir())
	systemRepo := newFakeTicketRepo()
	svc := &PaymentService{entClient: client}
	svc.SetSystemTicketService(NewSystemTicketService(systemRepo))
	user := createInvoiceTestUser(t, ctx, client, "notify")
	req := createInvoiceTestInvoice(t, ctx, client, user.ID, 1999, InvoiceStatusApproved)

	issued, err := svc.AdminIssueInvoiceRequest(ctx, req.ID, InvoiceAdminIssueInput{
		AdminID: 1, InvoiceNo: "INV-20260701", FileName: "invoice.pdf", ContentType: "application/pdf", Reader: bytes.NewReader([]byte("%PDF-test")),
	})

	require.NoError(t, err)
	require.True(t, issued.Downloadable)
	got := requireSystemTicketNotification(t, systemRepo, user.ID, SystemTicketEventInvoiceIssued, "invoice_issued:"+strconv.FormatInt(req.ID, 10))
	require.Contains(t, got.Message.Content, "你的发票已开具")
	require.Equal(t, float64(req.ID), got.Metadata["invoice_request_id"])
	require.Equal(t, "INV-20260701", got.Metadata["invoice_no"])
	require.Equal(t, "invoice.pdf", got.Metadata["file_name"])
}

func TestPaymentInvoiceIssueRejectsInvalidFileTypeAndLargeFile(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	t.Setenv("DATA_DIR", t.TempDir())
	svc := &PaymentService{entClient: client}
	user := createInvoiceTestUser(t, ctx, client, "issue")
	req := createInvoiceTestInvoice(t, ctx, client, user.ID, 10, InvoiceStatusApproved)

	_, err := svc.AdminIssueInvoiceRequest(ctx, req.ID, InvoiceAdminIssueInput{
		AdminID: 1, FileName: "invoice.exe", ContentType: "application/octet-stream", Reader: bytes.NewReader([]byte("x")),
	})
	require.Equal(t, "INVALID_INVOICE_FILE_TYPE", infraerrors.Reason(err))

	large := bytes.NewReader(bytes.Repeat([]byte("a"), int(defaultInvoiceMaxUploadBytes+1)))
	_, err = svc.AdminIssueInvoiceRequest(ctx, req.ID, InvoiceAdminIssueInput{
		AdminID: 1, FileName: "invoice.pdf", ContentType: "application/pdf", Reader: large,
	})
	require.Equal(t, "INVOICE_FILE_TOO_LARGE", infraerrors.Reason(err))

	entries, readErr := os.ReadDir(filepath.Join(os.Getenv("DATA_DIR"), defaultInvoiceStorageSubdir))
	if readErr == nil {
		require.Empty(t, entries)
	}
}

func TestPaymentInvoiceSanitizesDownloadFileName(t *testing.T) {
	require.Equal(t, "invoice.pdf", sanitizeInvoiceOriginalFileName("../invoice.pdf"))
	require.Equal(t, "invoice.pdf", sanitizeInvoiceOriginalFileName("..\\invoice.pdf"))
	require.Equal(t, "badinvoice.pdf", sanitizeInvoiceOriginalFileName("bad\r\ninvoice.pdf"))
	require.Equal(t, "invoice.pdf", sanitizeInvoiceOriginalFileName("\r\n"))
	require.NotContains(t, sanitizeInvoiceOriginalFileName("bad\r\ninvoice.pdf"), "\r")
	require.NotContains(t, sanitizeInvoiceOriginalFileName("bad\r\ninvoice.pdf"), "\n")
}

type invoiceTestOrderInput struct {
	userID       int64
	outTradeNo   string
	amount       float64
	payAmount    float64
	refundAmount float64
	status       string
	orderType    string
	currency     string
}

func createInvoiceTestUser(t *testing.T, ctx context.Context, client *dbent.Client, suffix string) *dbent.User {
	t.Helper()
	user, err := client.User.Create().
		SetEmail("invoice-" + suffix + "@example.com").
		SetPasswordHash("hash").
		SetUsername("invoice-" + suffix).
		Save(ctx)
	require.NoError(t, err)
	return user
}

func createInvoiceTestOrder(t *testing.T, ctx context.Context, client *dbent.Client, input invoiceTestOrderInput) *dbent.PaymentOrder {
	t.Helper()
	currency := input.currency
	if currency == "" {
		currency = payment.DefaultPaymentCurrency
	}
	orderType := input.orderType
	if orderType == "" {
		orderType = payment.OrderTypeBalance
	}
	status := input.status
	if status == "" {
		status = OrderStatusCompleted
	}
	order, err := client.PaymentOrder.Create().
		SetUserID(input.userID).
		SetUserEmail("invoice-order@example.com").
		SetUserName("invoice-order").
		SetAmount(input.amount).
		SetPayAmount(input.payAmount).
		SetFeeRate(0).
		SetRechargeCode("INV-" + input.outTradeNo).
		SetOutTradeNo(input.outTradeNo).
		SetPaymentType(payment.TypeAlipay).
		SetPaymentTradeNo("trade-" + input.outTradeNo).
		SetOrderType(orderType).
		SetStatus(status).
		SetRefundAmount(input.refundAmount).
		SetProviderSnapshot(map[string]any{
			"schema_version": 2,
			"currency":       currency,
		}).
		SetExpiresAt(time.Now().Add(time.Hour)).
		SetClientIP("127.0.0.1").
		SetSrcHost("api.example.com").
		Save(ctx)
	require.NoError(t, err)
	return order
}

func createInvoiceTestInvoice(t *testing.T, ctx context.Context, client *dbent.Client, userID int64, amount float64, status string) *dbent.InvoiceRequest {
	t.Helper()
	item, err := client.InvoiceRequest.Create().
		SetUserID(userID).
		SetAmount(amount).
		SetCurrency(payment.DefaultPaymentCurrency).
		SetInvoiceType(InvoiceTypeVATGeneral).
		SetTitle("ACME").
		SetTaxNumber("TAX").
		SetStatus(status).
		Save(ctx)
	require.NoError(t, err)
	return item
}

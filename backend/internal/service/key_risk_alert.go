package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

const keyRiskWindow = 5 * time.Minute

// Public projection shared by the keys page and the system message. Never include source keys.
type KeyRiskAlert struct {
	ID          int64     `json:"id"`
	KeyName     string    `json:"key_name"`
	APIKeyID    int64     `json:"api_key_id"`
	DetectedAt  time.Time `json:"detected_at"`
	SourceCount int       `json:"source_count"`
}
type KeyRiskNotification struct {
	KeyRiskAlert
	UserID int64
}
type KeyRiskAlertRepository interface {
	Scan(ctx context.Context, start, middle, end time.Time) error
	PendingNotifications(context.Context, int) ([]KeyRiskNotification, error)
	MarkNotified(ctx context.Context, id int64) error
	List(ctx context.Context, userID int64) ([]KeyRiskAlert, error)
	Ack(ctx context.Context, userID, id int64) (bool, error)
}
type keyRiskNotifier interface {
	NotifyUser(context.Context, int64, string, string, string, any) (*TicketDetail, bool, error)
}
type KeyRiskAlertService struct {
	KeyRiskAlertRepository
	tickets keyRiskNotifier
}

func ProvideKeyRiskAlertService(repo KeyRiskAlertRepository, tickets *SystemTicketService, wheel *TimingWheelService) *KeyRiskAlertService {
	s := &KeyRiskAlertService{repo, tickets}
	// Re-align to the next boundary after each run instead of accumulating the scan duration.
	var schedule func()
	schedule = func() {
		now := time.Now()
		next := now.Truncate(keyRiskWindow).Add(keyRiskWindow + 2*time.Second)
		wheel.Schedule("api-key-risk-alerts", next.Sub(now), func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			defer schedule()
			if err := s.scanAndNotify(ctx, time.Now()); err != nil {
				logger.LegacyPrintf("service.key_risk_alerts", "key risk scan/notification failed: %v", err)
			}
		})
	}
	schedule()
	return s
}

const KeyRiskEventType = "api_key_risk_alert"

func (s *KeyRiskAlertService) scanAndNotify(ctx context.Context, now time.Time) error {
	end := now.UTC().Truncate(keyRiskWindow)
	scanErr := s.Scan(ctx, end.Add(-2*keyRiskWindow), end.Add(-keyRiskWindow), end)
	// Delivery is independent of whether this window was already scanned by another instance.
	events, err := s.PendingNotifications(ctx, 100)
	if err != nil {
		return errors.Join(scanErr, err)
	}
	for _, e := range events {
		if ctx.Err() != nil {
			return errors.Join(scanErr, ctx.Err())
		}
		const eventType = KeyRiskEventType
		content := fmt.Sprintf("密钥风险提醒：密钥「%s」在连续两个 5 分钟时段均有来自 %d 个相同网络来源的重复请求。多来源使用不代表密钥已泄露，请核对设备、代理或共享服务。确认非本人使用时，建议轮换密钥。", e.KeyName, e.SourceCount)
		_, _, err := s.tickets.NotifyUser(ctx, e.UserID, eventType, fmt.Sprintf("%s:%d", eventType, e.ID), content, e.KeyRiskAlert)
		if err == nil {
			err = s.MarkNotified(ctx, e.ID)
		}
		if err != nil {
			scanErr = errors.Join(scanErr, fmt.Errorf("notify event %d: %w", e.ID, err))
		}
	}
	return scanErr
}

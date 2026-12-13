package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/geminicli"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
)

const PelicanPromptVersion = "pelican-v2"
const PelicanPrompt = `请生成一个可直接在安全沙箱中运行的动态 SVG 作品。

严格要求：
- 只返回完整 HTML 文档，不要解释文字，不要 Markdown 代码围栏。
- 页面只包含一个 SVG 画布，比例固定为 16:9，viewBox="0 0 960 540"。
- 画面主体是一只正在骑自行车的鹈鹕，必须完整显示鹈鹕、自行车和两个完整车轮。
- 车轮必须有轮胎、轮毂和轮辐，不能裁切、隐藏或只画半个车轮。
- 使用内联 CSS @keyframes 或 SVG 声明式动画实现自动动画，例如车轮旋转、云朵移动和身体轻微起伏。
- 动画加载后自动播放，不要生成播放、暂停或重播按钮。
- 不要标题、说明文字、卡片、导航栏或其他页面布局。
- 禁止 JavaScript、Canvas、iframe、音视频、链接、外链图片、外链字体和所有外部资源。
- 所有图形、样式和动画都必须写在 HTML 内部。
- HTML 必须以 <!DOCTYPE html> 开始，并以 </html> 结束。`
const legacyPelicanPrompt = "请生成一个精致、完整、独立的中文海边鹈鹕骑自行车动画 HTML：鹈鹕双脚连续踩踏，车轮持续转动，海浪和云层轻轻移动，循环流畅。使用内联 CSS keyframes 和 SVG，支持不同屏幕宽度。不得包含 JavaScript、外部资源、链接或网络请求。仅输出完整 HTML 文档，不加 Markdown 代码围栏或解释。"
const PelicanTestSettingsKey = "pelican_test_settings"

type PelicanTestSettings struct {
	HomePublicEnabled  bool                      `json:"home_public_enabled"`
	HomePublicGroupIDs []int64                   `json:"home_public_group_ids"`
	DisplayName        string                    `json:"display_name"`
	Prompt             string                    `json:"prompt"`
	ExtraPrompts       []string                  `json:"extra_prompts,omitempty"`
	Enabled            bool                      `json:"enabled"`
	Radar              *PelicanReferenceSettings `json:"radar,omitempty"`
	GroupOrder         []int64                   `json:"group_order,omitempty"`
}

// PelicanTestSettingsUpdate keeps enabled presence-aware: an older client that
// omits it must not accidentally turn the plaza off.
type PelicanTestSettingsUpdate struct {
	HomePublicEnabled  *bool                     `json:"home_public_enabled"`
	HomePublicGroupIDs *[]int64                  `json:"home_public_group_ids"`
	DisplayName        string                    `json:"display_name"`
	Prompt             string                    `json:"prompt"`
	ExtraPrompts       *[]string                 `json:"extra_prompts,omitempty"`
	Enabled            *bool                     `json:"enabled"`
	Radar              *PelicanReferenceSettings `json:"radar,omitempty"`
	GroupOrder         *[]int64                  `json:"group_order,omitempty"`
}

type PelicanTestMetadata struct {
	DisplayName string `json:"display_name"`
	Enabled     bool   `json:"enabled"`
}

type pelicanPromptSnapshot struct {
	prompt  string
	version string
}

var (
	ErrPelicanSettingsConflict = errors.New("pelican settings changed concurrently")
	ErrPelicanConflict         = errors.New("pelican test is already running")
	ErrPelicanNotFound         = errors.New("pelican test not found")
	ErrPelicanInvalid          = errors.New("invalid pelican test request")
	ErrPelicanPaused           = errors.New("pelican plan is paused after consecutive failures")
	ErrPelicanQuota            = errors.New("pelican plan daily call limit reached")
	ErrPelicanDisabled         = errors.New("pelican tests are disabled")
	ErrPelicanUpstreamClosed   = errors.New("pelican upstream stream closed")
	ErrPelicanUpstreamRequest  = errors.New("pelican upstream request failed")
	ErrPelicanUpstreamTimeout  = errors.New("pelican upstream timeout")
	ErrPelicanIncompleteHTML   = errors.New("pelican incomplete html")
)

type PelicanAuthorization struct {
	GroupIDs []int64
	Admin    bool
}
type PelicanPlan struct {
	HomeVisible           bool       `json:"home_visible"`
	PreferredAccountIDs   []int64    `json:"preferred_account_ids"`
	TimeoutSeconds        int        `json:"timeout_seconds"`
	ID                    int64      `json:"id"`
	GroupID               int64      `json:"group_id"`
	GroupName             string     `json:"group_name"`
	ModelID               string     `json:"model_id"`
	ModelIDs              []string   `json:"model_ids"`
	IntervalMinutes       int        `json:"interval_minutes"`
	Enabled               bool       `json:"enabled"`
	MaxResults            int        `json:"max_results"`
	MinChars              int        `json:"min_chars"`
	LastRunAt             *time.Time `json:"last_run_at,omitempty"`
	NextRunAt             *time.Time `json:"next_run_at,omitempty"`
	RunningUntil          *time.Time `json:"running_until,omitempty"`
	RunGeneration         int64      `json:"-"`
	DailyCallLimit        int        `json:"daily_call_limit"`
	FailurePauseThreshold int        `json:"failure_pause_threshold"`
	RetentionDays         int        `json:"retention_days"`
	DailyCallsUsed        int        `json:"daily_calls_used"`
	UsageDay              string     `json:"usage_day"`
	ConsecutiveFailedRuns int        `json:"consecutive_failed_runs"`
	PauseReason           string     `json:"pause_reason"`
	EstimatedCallsPerRun  int        `json:"estimated_calls_per_run"`
	LastRunCalls          int        `json:"last_run_calls"`
	ReasoningEffort       string     `json:"reasoning_effort"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}
type PelicanPlanInput struct {
	HomeVisible           *bool    `json:"home_visible"`
	PreferredAccountIDs   []int64  `json:"preferred_account_ids"`
	TimeoutSeconds        int      `json:"timeout_seconds"`
	GroupID               int64    `json:"group_id"`
	ModelID               string   `json:"model_id"`
	ModelIDs              []string `json:"model_ids"`
	modelIDsPresent       bool
	IntervalMinutes       int    `json:"interval_minutes"`
	Enabled               bool   `json:"enabled"`
	MaxResults            int    `json:"max_results"`
	MinChars              int    `json:"min_chars"`
	DailyCallLimit        int    `json:"daily_call_limit"`
	FailurePauseThreshold int    `json:"failure_pause_threshold"`
	RetentionDays         int    `json:"retention_days"`
	ReasoningEffort       string `json:"reasoning_effort"`
}

func (i *PelicanPlanInput) UnmarshalJSON(data []byte) error {
	type input PelicanPlanInput
	var decoded input
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*i = PelicanPlanInput(decoded)
	_, i.modelIDsPresent = fields["model_ids"]
	return nil
}

func pelicanModels(modelIDs []string, modelID string) []string {
	if len(modelIDs) > 0 {
		return modelIDs
	}
	return []string{modelID}
}

func normalizePelicanInput(i *PelicanPlanInput) error {
	if len(i.PreferredAccountIDs) > 50 {
		return ErrPelicanInvalid
	}
	accounts := make(map[int64]bool, len(i.PreferredAccountIDs))
	for _, id := range i.PreferredAccountIDs {
		if id <= 0 || accounts[id] {
			return ErrPelicanInvalid
		}
		accounts[id] = true
	}
	if i.PreferredAccountIDs == nil {
		i.PreferredAccountIDs = []int64{}
	}
	if i.ModelIDs == nil && !i.modelIDsPresent {
		i.ModelIDs = []string{i.ModelID}
	}
	if len(i.ModelIDs) < 1 || len(i.ModelIDs) > 10 {
		return ErrPelicanInvalid
	}
	seen := make(map[string]bool, len(i.ModelIDs))
	for index, model := range i.ModelIDs {
		model = strings.TrimSpace(model)
		if model == "" || len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") || !pelicanHTMLModel(model) || seen[model] {
			return ErrPelicanInvalid
		}
		seen[model] = true
		i.ModelIDs[index] = model
	}
	i.ModelID = i.ModelIDs[0]
	return nil
}

type PelicanResult struct {
	ReasoningEffort  *string    `json:"reasoning_effort"`
	ID               int64      `json:"id"`
	PlanID           int64      `json:"plan_id"`
	GroupID          int64      `json:"group_id"`
	AccountID        int64      `json:"account_id"`
	ModelID          string     `json:"model_id"`
	PromptVersion    string     `json:"prompt_version"`
	Status           string     `json:"status"`
	ErrorMessage     string     `json:"error_message"`
	ErrorCode        string     `json:"error_code"`
	ErrorMessageSafe string     `json:"error_message_safe"`
	LatencyMS        int64      `json:"latency_ms"`
	CharCount        int        `json:"char_count"`
	MinChars         int        `json:"min_chars"`
	StartedAt        time.Time  `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	HTML             string     `json:"html,omitempty"`
}
type PelicanEntry struct {
	ReasoningEffort   *string    `json:"reasoning_effort"`
	PlanID            int64      `json:"plan_id"`
	GroupID           int64      `json:"group_id"`
	GroupName         string     `json:"group_name"`
	Platform          string     `json:"platform"`
	AccountID         int64      `json:"account_id"`
	ModelID           string     `json:"model_id"`
	Status            string     `json:"status"`
	LatencyMS         int64      `json:"latency_ms"`
	CharCount         int        `json:"char_count"`
	MinChars          int        `json:"min_chars"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	HistoryCount      int        `json:"history_count"`
	RoundNumber       int64      `json:"round_number,omitempty"`
	ResultID          int64      `json:"result_id"`
	ArtworkResultID   *int64     `json:"artwork_result_id"`
	ArtworkFinishedAt *time.Time `json:"artwork_finished_at,omitempty"`
	ErrorMessage      string     `json:"error_message"`
	ErrorCode         string     `json:"error_code"`
	ErrorMessageSafe  string     `json:"error_message_safe"`
}
type PelicanGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}
type PelicanListResponse struct {
	Items    []PelicanEntry `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
	Groups   []PelicanGroup `json:"groups"`
}
type PelicanTestRepository interface {
	CreatePlan(context.Context, PelicanPlanInput, string) (*PelicanPlan, error)
	UpdatePlan(context.Context, int64, PelicanPlanInput, string) (*PelicanPlan, error)
	DeletePlan(context.Context, int64) error
	ListPlans(context.Context) ([]PelicanPlan, error)
	Claim(context.Context, int64, bool, time.Time) (*PelicanPlan, error)
	Finalize(context.Context, int64, int64) error
	// Release is retained for existing repository consumers; new runners use
	// Finalize so round counters are settled atomically.
	Release(context.Context, int64, int64) error
	CanRunAccount(context.Context, int64, int64, int64) (bool, error)
	ReserveAttempt(context.Context, int64, int64) error
	Resume(context.Context, int64) (*PelicanPlan, error)
	Cleanup(context.Context, int64, string) (int64, error)
	CleanupDue(context.Context) error
	ListGallery(context.Context, PelicanAuthorization, int64, int64, int, int) (*PelicanListResponse, error)
	ListHistory(context.Context, PelicanAuthorization, int64, int64) ([]PelicanResult, error)
	GetResult(context.Context, PelicanAuthorization, int64) (*PelicanResult, error)
	SaveResult(context.Context, *PelicanResult, int, int64) error
}
type PelicanTestExecutor interface {
	RunPelicanTest(context.Context, int64, string, string, string) (*PelicanResult, error)
}
type PelicanAccountSelector interface {
	SelectPelicanAccount(context.Context, int64, string) (*AccountSelectionResult, error)
}

// Rejected leases belong to the selector; a successful lease transfers to the
// runner. automatic marks the single permitted automatic fallback candidate.
type PelicanPreferredAccountSelector interface {
	SelectPreferredPelicanAccount(context.Context, int64, string, []int64, map[int64]struct{}) (*AccountSelectionResult, bool, error)
}

func releasePelicanSelection(selection *AccountSelectionResult) {
	if selection != nil && selection.ReleaseFunc != nil {
		release := selection.ReleaseFunc
		selection.ReleaseFunc = nil
		release()
	}
}

type pelicanGatewaySelector struct{ gateway *OpenAIGatewayService }

func (s pelicanGatewaySelector) SelectPelicanAccount(ctx context.Context, groupID int64, model string) (*AccountSelectionResult, error) {
	selection, _, err := s.gateway.SelectAccountWithScheduler(ctx, &groupID, "", "", model, nil, OpenAIUpstreamTransportHTTPSSE, false)
	return selection, err
}

// pelicanMixedSelector keeps the scheduler-backed OpenAI path intact and uses
// the existing account repository for platforms whose gateway scheduler is
// OpenAI-specific. The runner still rechecks membership, availability and
// model mapping immediately before reserving an attempt.
type pelicanMixedSelector struct {
	gateway     *OpenAIGatewayService
	accounts    AccountRepository
	groups      GroupRepository
	concurrency *ConcurrencyService
}

func (s pelicanMixedSelector) SelectPreferredPelicanAccount(ctx context.Context, groupID int64, model string, ids []int64, excluded map[int64]struct{}) (*AccountSelectionResult, bool, error) {
	group, err := s.groups.GetByIDLite(ctx, groupID)
	if err != nil {
		return nil, false, err
	}
	if group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
		return nil, false, ErrPelicanInvalid
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if _, rejected := excluded[id]; rejected {
			continue
		}
		account, err := s.accounts.GetByID(ctx, id)
		if err != nil && !errors.Is(err, ErrAccountNotFound) {
			return nil, false, err
		}
		if err == nil && account != nil && containsInt64(account.GroupIDs, groupID) &&
			pelicanAccountAvailableForGroup(account, group) && account.IsModelSupported(model) && pelicanHTMLModel(account.GetMappedModel(model)) {
			if s.concurrency == nil {
				return nil, false, errors.New("pelican concurrency service unavailable")
			}
			lease, leaseErr := s.concurrency.AcquireAccountSlot(ctx, id, account.Concurrency)
			selection := &AccountSelectionResult{Account: account}
			if lease != nil {
				selection.Acquired, selection.ReleaseFunc = lease.Acquired, lease.ReleaseFunc
			}
			if leaseErr == nil && selection.Acquired {
				return selection, false, nil
			}
			releasePelicanSelection(selection)
			if leaseErr != nil {
				return nil, false, leaseErr
			}
		}
		excluded[id] = struct{}{}
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if strings.EqualFold(group.Platform, PlatformOpenAI) && s.gateway != nil {
		selection, _, err := s.gateway.SelectAccountWithScheduler(ctx, &groupID, "", "", model, excluded, OpenAIUpstreamTransportHTTPSSE, false)
		if err != nil {
			releasePelicanSelection(selection)
			return nil, true, err
		}
		return selection, true, nil
	}
	accounts, err := s.accounts.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, true, err
	}
	for index := range accounts {
		account := &accounts[index]
		if _, rejected := excluded[account.ID]; rejected {
			continue
		}
		if !containsInt64(account.GroupIDs, groupID) || !pelicanAccountAvailableForGroup(account, group) || !account.IsModelSupported(model) || !pelicanHTMLModel(account.GetMappedModel(model)) {
			continue
		}
		if s.concurrency == nil {
			return nil, true, errors.New("pelican concurrency service unavailable")
		}
		lease, err := s.concurrency.AcquireAccountSlot(ctx, account.ID, account.Concurrency)
		selection := &AccountSelectionResult{Account: account}
		if lease != nil {
			selection.Acquired, selection.ReleaseFunc = lease.Acquired, lease.ReleaseFunc
		}
		if err != nil {
			releasePelicanSelection(selection)
			return nil, true, err
		}
		return selection, true, nil
	}
	return nil, true, nil
}

func (s pelicanMixedSelector) SelectPelicanAccount(ctx context.Context, groupID int64, model string) (*AccountSelectionResult, error) {
	group, err := s.groups.GetByIDLite(ctx, groupID)
	if err != nil || group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
		return nil, err
	}
	if strings.EqualFold(group.Platform, PlatformOpenAI) && s.gateway != nil {
		selection, _, selectErr := s.gateway.SelectAccountWithScheduler(ctx, &groupID, "", "", model, nil, OpenAIUpstreamTransportHTTPSSE, false)
		return selection, selectErr
	}
	accounts, err := s.accounts.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for index := range accounts {
		account := &accounts[index]
		if pelicanModelAccount(account) && strings.EqualFold(account.Platform, group.Platform) && account.IsModelSupported(model) && pelicanAccountAvailableForGroup(account, group) {
			if s.concurrency == nil {
				return nil, errors.New("pelican concurrency service unavailable")
			}
			lease, leaseErr := s.concurrency.AcquireAccountSlot(ctx, account.ID, account.Concurrency)
			if leaseErr != nil {
				return nil, leaseErr
			}
			return &AccountSelectionResult{Account: account, Acquired: lease.Acquired, ReleaseFunc: lease.ReleaseFunc}, nil
		}
	}
	return nil, nil
}

type PelicanTestService struct {
	repo       PelicanTestRepository
	accounts   AccountRepository
	groups     GroupRepository
	tester     PelicanTestExecutor
	selector   PelicanAccountSelector
	settings   SettingRepository
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	mu         sync.Mutex
	rootCtx    context.Context
	planGate   chan struct{}
	started    bool
	stopped    bool
	stopOnce   sync.Once
	done       chan struct{}
	reference  *pelicanReferenceCache
	homeWake   chan struct{}
	settingsMu sync.Mutex
}

func NewPelicanTestService(r PelicanTestRepository, a AccountRepository, g GroupRepository, t PelicanTestExecutor) *PelicanTestService {
	return &PelicanTestService{repo: r, accounts: a, groups: g, tester: t, planGate: make(chan struct{}, 4), done: make(chan struct{}), reference: newPelicanReferenceCache(), homeWake: make(chan struct{}, 1)}
}
func (s *PelicanTestService) SetAccountSelector(selector PelicanAccountSelector) {
	s.selector = selector
}
func (s *PelicanTestService) SetSettingsRepository(repo SettingRepository) { s.settings = repo }

func defaultPelicanTestSettings() PelicanTestSettings {
	return PelicanTestSettings{DisplayName: "鹈鹕测试", Prompt: PelicanPrompt, Enabled: true, HomePublicGroupIDs: []int64{}}
}

func validatePelicanTestSettings(settings PelicanTestSettings) error {
	if strings.TrimSpace(settings.DisplayName) == "" || utf8.RuneCountInString(settings.DisplayName) > 40 || 1+len(settings.ExtraPrompts) > 20 {
		return ErrPelicanInvalid
	}
	for _, prompt := range settings.promptPool() {
		if strings.TrimSpace(prompt) == "" || utf8.RuneCountInString(prompt) > 20000 {
			return ErrPelicanInvalid
		}
	}
	if len(settings.HomePublicGroupIDs) > 5 {
		return ErrPelicanInvalid
	}
	public := make(map[int64]bool, len(settings.HomePublicGroupIDs))
	for _, id := range settings.HomePublicGroupIDs {
		if id <= 0 || public[id] {
			return ErrPelicanInvalid
		}
		public[id] = true
	}
	if len(settings.GroupOrder) > 1000 {
		return ErrPelicanInvalid
	}
	seen := make(map[int64]bool, len(settings.GroupOrder))
	for _, id := range settings.GroupOrder {
		if id <= 0 || seen[id] {
			return ErrPelicanInvalid
		}
		seen[id] = true
	}
	return nil
}

func (s *PelicanTestService) GetSettings(ctx context.Context) (PelicanTestSettings, error) {
	defaults := defaultPelicanTestSettings()
	if s.settings == nil {
		return PelicanTestSettings{}, errors.New("pelican settings repository unavailable")
	}
	raw, err := s.settings.GetValue(ctx, PelicanTestSettingsKey)
	if errors.Is(err, ErrSettingNotFound) {
		return defaults, nil
	}
	if err != nil {
		return PelicanTestSettings{}, fmt.Errorf("get pelican test settings: %w", err)
	}
	return decodePelicanSettings(raw)
}

func decodePelicanSettings(raw string) (PelicanTestSettings, error) {
	defaults := defaultPelicanTestSettings()
	var err error
	// Seed defaults before decoding so legacy JSON with no enabled property is
	// compatible and resolves to enabled=true.
	settings := defaults
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return PelicanTestSettings{}, fmt.Errorf("parse pelican test settings: %w", err)
	}
	// Upgrade the previous built-in prompt without touching an administrator's
	// genuinely custom prompt.
	if settings.Prompt == legacyPelicanPrompt {
		settings.Prompt = PelicanPrompt
	}
	if err := validatePelicanTestSettings(settings); err != nil {
		return PelicanTestSettings{}, fmt.Errorf("invalid persisted pelican test settings")
	}
	// Persisted validation must not depend on an evolving external catalog:
	// a source label change cannot break the plaza's prompt/settings reads.
	if settings.Radar, err = normalizePelicanReferenceSettings(settings.Radar, nil); err != nil {
		return PelicanTestSettings{}, fmt.Errorf("invalid persisted pelican reference settings")
	}
	return settings, nil
}

func (s *PelicanTestService) UpdateSettings(ctx context.Context, input PelicanTestSettingsUpdate) (PelicanTestSettings, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if s.settings == nil {
		return PelicanTestSettings{}, errors.New("pelican settings repository unavailable")
	}
	previous, err := s.settings.GetValue(ctx, PelicanTestSettingsKey)
	missing := errors.Is(err, ErrSettingNotFound)
	settings := defaultPelicanTestSettings()
	if !missing && err == nil {
		settings, err = decodePelicanSettings(previous)
	}
	if !missing && err != nil {
		return PelicanTestSettings{}, err
	}
	if input.HomePublicEnabled != nil {
		settings.HomePublicEnabled = *input.HomePublicEnabled
	}
	if input.HomePublicGroupIDs != nil {
		settings.HomePublicGroupIDs = append([]int64{}, (*input.HomePublicGroupIDs)...)
	}
	settings.DisplayName = strings.TrimSpace(input.DisplayName)
	settings.Prompt = input.Prompt
	if input.ExtraPrompts != nil {
		settings.ExtraPrompts = append([]string(nil), (*input.ExtraPrompts)...)
	}
	if input.GroupOrder != nil {
		settings.GroupOrder = append([]int64(nil), (*input.GroupOrder)...)
	}
	if input.Enabled != nil {
		settings.Enabled = *input.Enabled
	}
	if input.Radar != nil {
		settings.Radar, err = normalizePelicanReferenceSettings(input.Radar, s.referenceCache().aliases())
		if err != nil {
			return PelicanTestSettings{}, err
		}
	}
	if err := validatePelicanTestSettings(settings); err != nil {
		return PelicanTestSettings{}, err
	}
	if (input.HomePublicGroupIDs != nil || (input.HomePublicEnabled != nil && *input.HomePublicEnabled)) && len(settings.HomePublicGroupIDs) > 0 {
		if s.repo == nil {
			return PelicanTestSettings{}, ErrPelicanInvalid
		}
		plans, err := s.repo.ListPlans(ctx)
		if err != nil {
			return PelicanTestSettings{}, err
		}
		available := make(map[int64]bool, len(plans))
		for _, plan := range plans {
			available[plan.GroupID] = true
		}
		for _, id := range settings.HomePublicGroupIDs {
			if !available[id] {
				return PelicanTestSettings{}, ErrPelicanInvalid
			}
		}
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return PelicanTestSettings{}, fmt.Errorf("encode pelican test settings: %w", err)
	}
	if writer, ok := s.repo.(interface {
		CompareAndSetPelicanSettings(context.Context, string, bool, string) error
	}); ok {
		err = writer.CompareAndSetPelicanSettings(ctx, previous, missing, string(raw))
	} else {
		err = s.settings.Set(ctx, PelicanTestSettingsKey, string(raw))
	}
	if err != nil {
		return PelicanTestSettings{}, fmt.Errorf("save pelican test settings: %w", err)
	}
	s.notifyHomeWorker()
	return settings, nil
}

func (s *PelicanTestService) Metadata(ctx context.Context) (PelicanTestMetadata, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return PelicanTestMetadata{}, err
	}
	return PelicanTestMetadata{DisplayName: settings.DisplayName, Enabled: settings.Enabled}, nil
}

func (s *PelicanTestService) promptSnapshot(ctx context.Context) (pelicanPromptSnapshot, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return pelicanPromptSnapshot{}, err
	}
	return settings.promptPicker(rand.IntN)(), nil
}

func snapshotPelicanPrompt(prompt string) pelicanPromptSnapshot {
	if prompt == PelicanPrompt {
		return pelicanPromptSnapshot{prompt: prompt, version: PelicanPromptVersion}
	}
	digest := sha256.Sum256([]byte(prompt))
	return pelicanPromptSnapshot{prompt: prompt, version: "pelican-" + hex.EncodeToString(digest[:])}
}

func (settings PelicanTestSettings) promptPool() []string {
	return append([]string{settings.Prompt}, settings.ExtraPrompts...)
}

func (settings PelicanTestSettings) promptPicker(draw func(int) int) func() pelicanPromptSnapshot {
	pool := settings.promptPool()
	return func() pelicanPromptSnapshot {
		if len(pool) == 1 {
			return snapshotPelicanPrompt(pool[0])
		}
		return snapshotPelicanPrompt(pool[draw(len(pool))])
	}
}

func (s *PelicanTestService) allowUserAccess(ctx context.Context, auth PelicanAuthorization) error {
	if auth.Admin {
		return nil
	}
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Enabled {
		return ErrPelicanDisabled
	}
	return nil
}
func (s *PelicanTestService) ListGallery(c context.Context, a PelicanAuthorization, g, ac int64, p, ps int) (*PelicanListResponse, error) {
	settings, err := s.GetSettings(c)
	if err != nil {
		return nil, err
	}
	if !a.Admin && !settings.Enabled {
		return nil, ErrPelicanDisabled
	}
	if len(settings.GroupOrder) > 0 {
		ordered, ok := s.repo.(interface {
			ListGalleryWithGroupOrder(context.Context, PelicanAuthorization, int64, int64, int, int, []int64) (*PelicanListResponse, error)
		})
		if !ok {
			return nil, errors.New("pelican gallery ordering repository unavailable")
		}
		return ordered.ListGalleryWithGroupOrder(c, a, g, ac, p, ps, settings.GroupOrder)
	}
	return s.repo.ListGallery(c, a, g, ac, p, ps)
}
func (s *PelicanTestService) ListHistory(c context.Context, a PelicanAuthorization, p, ac int64) ([]PelicanResult, error) {
	if err := s.allowUserAccess(c, a); err != nil {
		return nil, err
	}
	return s.repo.ListHistory(c, a, p, ac)
}
func (s *PelicanTestService) ListHistoryForModel(c context.Context, a PelicanAuthorization, p, ac int64, model string) ([]PelicanResult, error) {
	if err := s.allowUserAccess(c, a); err != nil {
		return nil, err
	}
	if repository, ok := s.repo.(interface {
		ListHistoryForModel(context.Context, PelicanAuthorization, int64, int64, string) ([]PelicanResult, error)
	}); ok {
		return repository.ListHistoryForModel(c, a, p, ac, model)
	}
	if model != "" {
		return nil, ErrPelicanInvalid
	}
	return s.repo.ListHistory(c, a, p, ac)
}
func (s *PelicanTestService) GetResult(c context.Context, a PelicanAuthorization, id int64) (*PelicanResult, error) {
	if err := s.allowUserAccess(c, a); err != nil {
		return nil, err
	}
	return s.repo.GetResult(c, a, id)
}
func (s *PelicanTestService) ListPlans(c context.Context) ([]PelicanPlan, error) {
	plans, err := s.repo.ListPlans(c)
	if err != nil {
		return nil, err
	}
	for i := range plans {
		if plans[i].PreferredAccountIDs == nil {
			plans[i].PreferredAccountIDs = []int64{}
		}
		plans[i].ModelIDs = pelicanModels(plans[i].ModelIDs, plans[i].ModelID)
		plans[i].ModelID = plans[i].ModelIDs[0]
		plans[i].EstimatedCallsPerRun = len(plans[i].ModelIDs)
	}
	return plans, nil
}

// Models returns locally configured, HTML-capable IDs for an active OpenAI
// group. It reads repositories only, so transient scheduling state cannot erase
// configured choices and no provider is contacted.
func (s *PelicanTestService) Models(c context.Context, groupID int64) ([]string, error) {
	models, _, err := s.modelsForGroup(c, groupID)
	return models, err
}

type PelicanSelectableAccount struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (s *PelicanTestService) Accounts(ctx context.Context, groupID int64) ([]PelicanSelectableAccount, error) {
	if groupID <= 0 || s.groups == nil || s.accounts == nil {
		return nil, ErrPelicanInvalid
	}
	group, err := s.groups.GetByIDLite(ctx, groupID)
	if err != nil && !errors.Is(err, ErrGroupNotFound) {
		return nil, err
	}
	if err != nil || group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
		return nil, ErrPelicanInvalid
	}
	accounts, err := s.accounts.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	out := make([]PelicanSelectableAccount, 0, len(accounts))
	for _, account := range accounts {
		if account.IsActive() && pelicanModelAccount(&account) && strings.EqualFold(account.Platform, group.Platform) && containsInt64(account.GroupIDs, groupID) {
			out = append(out, PelicanSelectableAccount{ID: account.ID, Name: account.Name})
		}
	}
	return out, nil
}

func (s *PelicanTestService) validatePreferredAccounts(ctx context.Context, i PelicanPlanInput) error {
	if len(i.PreferredAccountIDs) == 0 {
		return nil
	}
	accounts, err := s.Accounts(ctx, i.GroupID)
	if err != nil {
		return err
	}
	allowed := make(map[int64]bool, len(accounts))
	for _, account := range accounts {
		allowed[account.ID] = true
	}
	for _, id := range i.PreferredAccountIDs {
		if !allowed[id] {
			return ErrPelicanInvalid
		}
	}
	return nil
}

func (s *PelicanTestService) modelsForGroup(c context.Context, groupID int64) ([]string, *Group, error) {
	if groupID <= 0 || s.groups == nil || s.accounts == nil {
		return nil, nil, ErrPelicanInvalid
	}
	group, err := s.groups.GetByIDLite(c, groupID)
	if err != nil {
		return nil, nil, err
	}
	if group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
		return nil, nil, ErrPelicanInvalid
	}
	accounts, err := s.accounts.ListByGroup(c, groupID)
	if err != nil {
		return nil, nil, err
	}
	candidates := make(map[string]struct{})
	for index := range accounts {
		account := &accounts[index]
		if !pelicanModelAccount(account) || !strings.EqualFold(account.Platform, group.Platform) {
			continue
		}
		mapping := account.GetModelMapping()
		allowDefaults := len(mapping) == 0 || account.IsOpenAIPassthroughEnabled()
		for requested, mapped := range mapping {
			requested = strings.TrimSpace(requested)
			if strings.Contains(requested, "*") {
				allowDefaults = true
				continue
			}
			if pelicanHTMLModel(requested) && pelicanHTMLModel(mapped) {
				candidates[requested] = struct{}{}
			}
		}
		if allowDefaults {
			for _, model := range pelicanDefaultModelIDs(group.Platform) {
				if pelicanHTMLModel(model) {
					candidates[model] = struct{}{}
				}
			}
		}
		if group.CustomModelsListEnabled() {
			for _, model := range group.ModelsListConfig.Models {
				if model = strings.TrimSpace(model); pelicanHTMLModel(model) {
					candidates[model] = struct{}{}
				}
			}
		}
	}
	if group.CustomModelsListEnabled() {
		allowed := make(map[string]struct{}, len(group.ModelsListConfig.Models))
		for _, model := range group.ModelsListConfig.Models {
			if model = strings.TrimSpace(model); pelicanHTMLModel(model) {
				allowed[model] = struct{}{}
			}
		}
		for model := range candidates {
			if _, ok := allowed[model]; !ok {
				delete(candidates, model)
			}
		}
	}
	models := make([]string, 0, len(candidates))
	for model := range candidates {
		for index := range accounts {
			account := &accounts[index]
			if pelicanModelAccount(account) && strings.EqualFold(account.Platform, group.Platform) && account.IsModelSupported(model) && pelicanHTMLModel(account.GetMappedModel(model)) {
				models = append(models, model)
				break
			}
		}
	}
	sort.Strings(models)
	return models, group, nil
}

func pelicanModelAccount(account *Account) bool {
	if account == nil || !pelicanPlatformAccountTypeSupported(account.Platform, account.Type) {
		return false
	}
	return !account.IsOpenAIAgentIdentity() && !account.IsShadow()
}

// pelicanPlatformAccountTypeSupported mirrors the account-test router before
// the runner acquires a shared slot or reserves a plan attempt.
func pelicanPlatformAccountTypeSupported(platform, accountType string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformOpenAI:
		return accountType == AccountTypeAPIKey || accountType == AccountTypeOAuth || accountType == AccountTypeSetupToken
	case PlatformAnthropic:
		return accountType == AccountTypeAPIKey || accountType == AccountTypeOAuth || accountType == AccountTypeSetupToken || accountType == AccountTypeBedrock || accountType == AccountTypeServiceAccount
	case PlatformGemini:
		return accountType == AccountTypeAPIKey || accountType == AccountTypeOAuth || accountType == AccountTypeServiceAccount
	case PlatformGrok:
		return accountType == AccountTypeOAuth
	case PlatformAntigravity:
		return accountType == AccountTypeAPIKey || accountType == AccountTypeOAuth
	case PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax:
		return accountType == AccountTypeAPIKey
	default:
		return false
	}
}

func pelicanPlatformSupported(platform string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformGrok, PlatformAntigravity, PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax:
		return true
	default:
		return false
	}
}

func pelicanDefaultModelIDs(platform string) []string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformOpenAI:
		return openai.DefaultModelIDs()
	case PlatformAnthropic:
		return claude.DefaultModelIDs()
	case PlatformGemini:
		models := make([]string, 0, len(geminicli.DefaultModels))
		for _, model := range geminicli.DefaultModels {
			models = append(models, model.ID)
		}
		return models
	case PlatformGrok:
		return xai.DefaultModelIDs()
	case PlatformAntigravity:
		models := antigravity.DefaultModels()
		ids := make([]string, 0, len(models))
		for _, model := range models {
			ids = append(ids, model.ID)
		}
		return ids
	case PlatformKimi:
		return []string{"kimi-k2.6", "kimi-k2.5", "kimi-k2", "kimi-k3"}
	case PlatformZhipu:
		return []string{"glm-5.3", "glm-5.2", "glm-4.7", "glm-4.5-air"}
	case PlatformDeepseek:
		return []string{"deepseek-chat", "deepseek-reasoner", "deepseek-v4-pro", "deepseek-v4-flash"}
	case PlatformMiniMax:
		return MiniMaxDefaultModels()
	default:
		return nil
	}
}

func pelicanHTMLModel(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" || strings.Contains(model, "*") || isOpenAIImageModel(model) {
		return false
	}
	lower := strings.ToLower(model)
	for _, prefix := range []string{"gpt-image-", "dall-e", "sora", "text-embedding-", "embedding-", "tts-", "whisper", "omni-moderation", "moderation", "realtime", "gpt-realtime", "gpt-audio", "gpt-4o-mini-tts", "gpt-4o-transcribe", "gpt-4o-mini-transcribe"} {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	return true
}

func (s *PelicanTestService) validPlanModel(c context.Context, groupID int64, model string) (*Group, error) {
	if !pelicanHTMLModel(model) {
		return nil, ErrPelicanInvalid
	}
	models, group, err := s.modelsForGroup(c, groupID)
	if err != nil {
		return nil, err
	}
	for _, allowed := range models {
		if allowed == model {
			return group, nil
		}
	}
	return nil, ErrPelicanInvalid
}
func pelicanTestTimeout(seconds int) time.Duration {
	if seconds == 0 {
		seconds = 180
	}
	return time.Duration(seconds) * time.Second
}

func validPelicanInput(i PelicanPlanInput) error {
	if (i.TimeoutSeconds != 0 && (i.TimeoutSeconds < 30 || i.TimeoutSeconds > 3600)) || i.GroupID <= 0 || strings.TrimSpace(i.ModelID) == "" || len(i.ModelID) > 200 || isOpenAIImageModel(i.ModelID) || strings.ContainsAny(i.ModelID, "\r\n\x00") || i.IntervalMinutes < 15 || i.IntervalMinutes > 1440 || i.MaxResults < 1 || i.MaxResults > 50 || i.MinChars < 100 || i.MinChars > 50000 || i.DailyCallLimit < 0 || i.DailyCallLimit > 100000 || i.FailurePauseThreshold < 0 || i.FailurePauseThreshold > 100 || i.RetentionDays < 0 || i.RetentionDays > 3650 || !validPelicanReasoningEffort(i.ReasoningEffort) {
		return ErrPelicanInvalid
	}
	return nil
}

func validPelicanReasoningEffort(effort string) bool {
	switch effort {
	case "", "none", "minimal", "low", "medium", "high", "xhigh":
		return true
	default:
		return false
	}
}
func (s *PelicanTestService) CreatePlan(c context.Context, i PelicanPlanInput) (*PelicanPlan, error) {
	if e := normalizePelicanInput(&i); e != nil {
		return nil, e
	}
	if e := validPelicanInput(i); e != nil {
		return nil, e
	}
	g, e := s.validPlanModel(c, i.GroupID, i.ModelID)
	if e != nil {
		return nil, e
	}
	for _, model := range i.ModelIDs[1:] {
		if _, err := s.validPlanModel(c, i.GroupID, model); err != nil {
			return nil, err
		}
	}
	i.Enabled = false
	if err := s.validatePreferredAccounts(c, i); err != nil {
		return nil, err
	}
	return s.repo.CreatePlan(c, i, g.Name)
}
func (s *PelicanTestService) UpdatePlan(c context.Context, id int64, i PelicanPlanInput) (*PelicanPlan, error) {
	if e := normalizePelicanInput(&i); e != nil {
		return nil, e
	}
	if e := validPelicanInput(i); e != nil {
		return nil, e
	}
	g, e := s.validPlanModel(c, i.GroupID, i.ModelID)
	if e != nil {
		return nil, e
	}
	for _, model := range i.ModelIDs[1:] {
		if _, err := s.validPlanModel(c, i.GroupID, model); err != nil {
			return nil, err
		}
	}
	if err := s.validatePreferredAccounts(c, i); err != nil {
		return nil, err
	}
	return s.repo.UpdatePlan(c, id, i, g.Name)
}
func (s *PelicanTestService) DeletePlan(c context.Context, id int64) error {
	return s.repo.DeletePlan(c, id)
}
func (s *PelicanTestService) Resume(c context.Context, id int64) (*PelicanPlan, error) {
	return s.repo.Resume(c, id)
}
func (s *PelicanTestService) Cleanup(c context.Context, id int64, scope string) (int64, error) {
	if scope != "failed" && scope != "expired" {
		return 0, ErrPelicanInvalid
	}
	return s.repo.Cleanup(c, id, scope)
}
func (s *PelicanTestService) RunNow(c context.Context, id int64) error {
	return s.claimAndRun(c, id, true)
}
func (s *PelicanTestService) claimAndRun(c context.Context, id int64, manual bool) error {
	s.mu.Lock()
	if s.stopped || s.rootCtx == nil || s.rootCtx.Err() != nil {
		s.mu.Unlock()
		return ErrPelicanConflict
	}
	runCtx := s.rootCtx
	select {
	case s.planGate <- struct{}{}:
	default:
		s.mu.Unlock()
		return ErrPelicanConflict
	}
	// Register work under the same lock Stop uses before it begins waiting.
	s.wg.Add(1)
	s.mu.Unlock()
	claimCtx, cancel := context.WithTimeout(c, 10*time.Second)
	stopCancel := context.AfterFunc(runCtx, cancel)
	defer func() { stopCancel(); cancel() }()
	settings, e := s.GetSettings(claimCtx)
	if e != nil {
		<-s.planGate
		s.wg.Done()
		return e
	}
	if !settings.Enabled {
		<-s.planGate
		s.wg.Done()
		return ErrPelicanDisabled
	}
	nextPrompt := settings.promptPicker(rand.IntN)
	p, e := s.repo.Claim(claimCtx, id, manual, time.Now())
	if e != nil {
		<-s.planGate
		s.wg.Done()
		return e
	}
	go func() { defer s.wg.Done(); s.run(runCtx, p, nextPrompt) }()
	return nil
}
func (s *PelicanTestService) run(c context.Context, p *PelicanPlan, nextPrompt func() pelicanPromptSnapshot) {
	defer func() { <-s.planGate }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.repo.Finalize(ctx, p.ID, p.RunGeneration); err != nil {
			log.Printf("pelican plan %d: finalize failed", p.ID)
		}
	}()
	models := append([]string(nil), pelicanModels(p.ModelIDs, p.ModelID)...)
	timeout := pelicanTestTimeout(p.TimeoutSeconds)
	// Ten seconds per model covers metadata saves; reserve an additional
	// minute for round bookkeeping. Claim holds a further minute for finalize.
	planCtx, cancelPlan := context.WithTimeout(c, time.Duration(len(models))*(timeout+10*time.Second)+time.Minute)
	defer cancelPlan()
	for _, model := range models {
		if planCtx.Err() != nil {
			break
		}
		modelPlan := *p
		modelPlan.ModelID = model
		if !s.runModel(planCtx, &modelPlan, nextPrompt()) {
			break
		}
	}
}

func (s *PelicanTestService) runModel(planCtx context.Context, p *PelicanPlan, snapshot pelicanPromptSnapshot) bool {
	if len(p.PreferredAccountIDs) > 0 {
		return s.runPreferredModel(planCtx, p, snapshot)
	}
	accountCtx, cancel := context.WithTimeout(planCtx, pelicanTestTimeout(p.TimeoutSeconds))
	defer cancel()
	started := time.Now()
	if s.selector == nil {
		s.save(planCtx, p, 0, nil, "skipped", "group_scheduler_unavailable", started, snapshot)
		return true
	}
	selection, err := s.selector.SelectPelicanAccount(accountCtx, p.GroupID, p.ModelID)
	if selection != nil && selection.ReleaseFunc != nil {
		defer selection.ReleaseFunc()
	}
	if err != nil || selection == nil || selection.Account == nil {
		s.save(planCtx, p, 0, nil, "skipped", "group_scheduler_unavailable", started, snapshot)
		return true
	}
	if !selection.Acquired {
		s.save(planCtx, p, 0, nil, "skipped", "group_busy", started, snapshot)
		return true
	}
	a := selection.Account
	fresh, err := s.accounts.GetByID(accountCtx, a.ID)
	group, groupErr := s.groups.GetByIDLite(accountCtx, p.GroupID)
	member := fresh != nil && containsInt64(fresh.GroupIDs, p.GroupID)
	if reason := pelicanSkipReason(fresh, err, group, groupErr, member); reason != "" {
		s.save(accountCtx, p, a.ID, nil, "skipped", reason, started, snapshot)
		return true
	}
	if !fresh.IsModelSupported(p.ModelID) {
		s.save(accountCtx, p, a.ID, nil, "skipped", "account_model_not_allowed", started, snapshot)
		return true
	}
	if !pelicanHTMLModel(fresh.GetMappedModel(p.ModelID)) {
		s.save(accountCtx, p, a.ID, nil, "skipped", "model_not_html_capable", started, snapshot)
		return true
	}
	allowed, checkErr := s.repo.CanRunAccount(accountCtx, p.ID, p.RunGeneration, a.ID)
	if checkErr != nil || !allowed || accountCtx.Err() != nil {
		s.save(accountCtx, p, a.ID, nil, "skipped", "plan_changed", started, snapshot)
		return true
	}
	if err := s.repo.ReserveAttempt(accountCtx, p.ID, p.RunGeneration); err != nil {
		reason := "daily_call_limit_reached"
		if !errors.Is(err, ErrPelicanQuota) {
			reason = "quota_reservation_failed"
		}
		s.save(accountCtx, p, a.ID, nil, "skipped", reason, started, snapshot)
		return false
	}
	x, err := s.tester.RunPelicanTest(accountCtx, a.ID, p.ModelID, snapshot.prompt, p.ReasoningEffort)
	if err != nil || accountCtx.Err() != nil || x == nil {
		code, safe := classifyPelicanFailure(err, accountCtx)
		s.saveFailure(accountCtx, p, a.ID, "generation failed or timed out", code, safe, started, snapshot)
		return true
	}
	s.save(accountCtx, p, a.ID, x, "success", "", started, snapshot)
	return true
}

func (s *PelicanTestService) runPreferredModel(planCtx context.Context, p *PelicanPlan, snapshot pelicanPromptSnapshot) bool {
	ctx, cancel := context.WithTimeout(planCtx, pelicanTestTimeout(p.TimeoutSeconds))
	defer cancel()
	started := time.Now()
	skip := func(id int64, reason string) {
		s.save(planCtx, p, id, nil, "skipped", reason, started, snapshot)
	}
	selector, ok := s.selector.(PelicanPreferredAccountSelector)
	if !ok || len(p.PreferredAccountIDs) > 50 {
		skip(0, "preferred_scheduler_unavailable")
		return true
	}
	excluded := make(map[int64]struct{})
	for attempt := 0; attempt <= len(p.PreferredAccountIDs); attempt++ {
		if ctx.Err() != nil {
			skip(0, "plan_changed")
			return true
		}
		selection, automatic, err := selector.SelectPreferredPelicanAccount(ctx, p.GroupID, p.ModelID, p.PreferredAccountIDs, excluded)
		if err != nil || selection == nil || selection.Account == nil || !selection.Acquired {
			releasePelicanSelection(selection)
			skip(0, "group_scheduler_unavailable")
			return true
		}
		id := selection.Account.ID
		_, rejected := excluded[id]
		excluded[id] = struct{}{}
		if rejected {
			releasePelicanSelection(selection)
			skip(id, "group_scheduler_unavailable")
			return true
		}
		fresh, accountErr := s.accounts.GetByID(ctx, id)
		if accountErr != nil && !errors.Is(accountErr, ErrAccountNotFound) {
			releasePelicanSelection(selection)
			skip(id, "account_lookup_failed")
			return true
		}
		group, groupErr := s.groups.GetByIDLite(ctx, p.GroupID)
		if ctx.Err() != nil || groupErr != nil || group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
			releasePelicanSelection(selection)
			skip(id, "group_unavailable")
			return true
		}
		reason := pelicanSkipReason(fresh, accountErr, group, nil, fresh != nil && containsInt64(fresh.GroupIDs, p.GroupID))
		if reason == "" && !fresh.IsModelSupported(p.ModelID) {
			reason = "account_model_not_allowed"
		}
		if reason == "" && !pelicanHTMLModel(fresh.GetMappedModel(p.ModelID)) {
			reason = "model_not_html_capable"
		}
		if reason != "" {
			releasePelicanSelection(selection)
			if automatic {
				skip(id, reason)
				return true
			}
			continue
		}
		// From this point there is no reselection: generation/quota/provider
		// failures are model terminal. The runner owns this one lease.
		defer releasePelicanSelection(selection)
		allowed, checkErr := s.repo.CanRunAccount(ctx, p.ID, p.RunGeneration, id)
		if checkErr != nil || !allowed || ctx.Err() != nil {
			skip(id, "plan_changed")
			return true
		}
		if err := s.repo.ReserveAttempt(ctx, p.ID, p.RunGeneration); err != nil {
			reason := "quota_reservation_failed"
			if errors.Is(err, ErrPelicanQuota) {
				reason = "daily_call_limit_reached"
			}
			skip(id, reason)
			return false
		}
		if ctx.Err() != nil {
			skip(id, "plan_changed")
			return true
		}
		result, err := s.tester.RunPelicanTest(ctx, id, p.ModelID, snapshot.prompt, p.ReasoningEffort)
		if err != nil || ctx.Err() != nil || result == nil {
			code, safe := classifyPelicanFailure(err, ctx)
			s.saveFailure(ctx, p, id, "generation failed or timed out", code, safe, started, snapshot)
		} else {
			s.save(ctx, p, id, result, "success", "", started, snapshot)
		}
		return true
	}
	skip(0, "group_scheduler_unavailable")
	return true
}

func classifyPelicanFailure(err error, ctx context.Context) (string, string) {
	ctxTimedOut := ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)
	if ctxTimedOut || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrPelicanUpstreamTimeout) {
		return "upstream_timeout", "上游请求超时"
	}
	var incomplete *pelicanIncompleteHTMLError
	if errors.As(err, &incomplete) && strings.TrimSpace(incomplete.reason) != "" {
		return "incomplete_html", "返回的 HTML 内容不完整：" + incomplete.reason
	}
	if errors.Is(err, ErrPelicanIncompleteHTML) {
		return "incomplete_html", "返回的 HTML 内容不完整"
	}
	if errors.Is(err, ErrPelicanUpstreamClosed) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "upstream_stream_closed", "上游响应中途断流"
	}
	if errors.Is(err, ErrPelicanUpstreamRequest) {
		var detail *pelicanRequestFailure
		if errors.As(err, &detail) {
			return "upstream_request_failed", "上游请求失败：" + detail.safe
		}
		return "upstream_request_failed", "上游请求失败"
	}
	return "generation_failed", "生成失败"
}
func pelicanSkipReason(account *Account, accountErr error, group *Group, groupErr error, member bool) string {
	if accountErr != nil || account == nil {
		return "account_lookup_failed"
	}
	if groupErr != nil || group == nil || !group.IsActive() || !pelicanPlatformSupported(group.Platform) {
		return "group_unavailable"
	}
	if !member {
		return "account_not_in_group"
	}
	if !pelicanModelAccount(account) || !strings.EqualFold(account.Platform, group.Platform) {
		return "account_unsupported"
	}
	if !account.IsActive() {
		return "account_inactive"
	}
	if !account.Schedulable {
		return "account_scheduling_disabled"
	}
	now := time.Now()
	if account.ExpiresAt != nil && !account.ExpiresAt.After(now) {
		return "account_expired"
	}
	if account.IsRateLimited() {
		return "account_rate_limited"
	}
	if account.IsOverloaded() || (account.TempUnschedulableUntil != nil && now.Before(*account.TempUnschedulableUntil)) {
		return "account_cooldown"
	}
	if !account.IsAvailableAt(now) {
		return "account_outside_schedule"
	}
	if account.IsAPIKeyOrBedrock() && account.IsQuotaExceeded() {
		return "account_quota_exceeded"
	}
	if !account.IsSchedulable() {
		return "account_unavailable"
	}
	return ""
}

// pelicanAccountAvailable is also used by the provider adapter before it
// constructs an upstream request. Keep that paid-call guard aligned with the
// runner's classified skip reasons.
func pelicanAccountAvailable(account *Account) bool {
	if account == nil {
		return false
	}
	return pelicanAccountAvailableForGroup(account, &Group{Platform: account.Platform, Status: StatusActive})
}

func pelicanAccountAvailableForGroup(account *Account, group *Group) bool {
	return pelicanSkipReason(account, nil, group, nil, true) == ""
}
func (s *PelicanTestService) save(c context.Context, p *PelicanPlan, id int64, x *PelicanResult, status, msg string, started time.Time, snapshot pelicanPromptSnapshot) {
	r := PelicanResult{PlanID: p.ID, GroupID: p.GroupID, AccountID: id, ModelID: p.ModelID, PromptVersion: snapshot.version, Status: status, ErrorMessage: msg, MinChars: p.MinChars, StartedAt: started, LatencyMS: time.Since(started).Milliseconds()}
	finished := time.Now()
	r.ReasoningEffort = &p.ReasoningEffort
	r.FinishedAt = &finished
	if x != nil {
		r.HTML = x.HTML
		r.CharCount = utf8.RuneCountInString(x.HTML)
		if len(r.HTML) > 256*1024 {
			r.Status = "failed"
			r.ErrorMessage = "generated content exceeds limit"
			r.ErrorCode = "incomplete_html"
			r.ErrorMessageSafe = "返回的 HTML 内容不完整"
			r.HTML = ""
		} else if !pelicanHTMLStart.MatchString(r.HTML) || !pelicanHTMLEnd.MatchString(r.HTML) {
			r.Status = "failed"
			r.ErrorMessage = "generated content is incomplete"
			r.ErrorCode = "incomplete_html"
			r.ErrorMessageSafe = "返回的 HTML 内容不完整"
			r.HTML = ""
		} else if r.CharCount < p.MinChars {
			r.Status = "failed"
			r.ErrorMessage = "generated content is too short"
			r.ErrorCode = "incomplete_html"
			r.ErrorMessageSafe = "生成内容过短"
			r.HTML = ""
		}
	}
	if r.Status == "failed" && r.ErrorCode == "" {
		r.ErrorCode, r.ErrorMessageSafe = classifyPelicanFailure(nil, c)
	}
	// Persist timeout/failure metadata even when the provider context expired.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c), 3*time.Second)
	defer cancel()
	if err := s.repo.SaveResult(ctx, &r, p.MaxResults, p.RunGeneration); err != nil {
		log.Printf("pelican plan %d account %d: result save failed", p.ID, id)
	} else if r.Status == "success" && p.HomeVisible {
		s.notifyHomeWorker()
	}
}

func (s *PelicanTestService) saveFailure(c context.Context, p *PelicanPlan, id int64, msg, code, safe string, started time.Time, snapshot pelicanPromptSnapshot) {
	r := PelicanResult{PlanID: p.ID, GroupID: p.GroupID, AccountID: id, ModelID: p.ModelID, PromptVersion: snapshot.version, Status: "failed", ErrorMessage: msg, ErrorCode: code, ErrorMessageSafe: safe, MinChars: p.MinChars, StartedAt: started, LatencyMS: time.Since(started).Milliseconds()}
	finished := time.Now()
	r.FinishedAt = &finished
	r.ReasoningEffort = &p.ReasoningEffort
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c), 3*time.Second)
	defer cancel()
	if err := s.repo.SaveResult(ctx, &r, p.MaxResults, p.RunGeneration); err != nil {
		log.Printf("pelican plan %d account %d: result save failed", p.ID, id)
	}
}
func (s *PelicanTestService) Start(c context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.stopped {
		return
	}
	ctx, cancel := context.WithCancel(c)
	s.cancel = cancel
	s.started = true
	s.rootCtx = ctx
	s.startHomeWorker(ctx)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		// Run once on startup so disabled plans are retained promptly; the
		// separate bounded context also keeps shutdown responsive.
		cleanupCtx, cleanupCancel := context.WithTimeout(ctx, 30*time.Second)
		if err := s.repo.CleanupDue(cleanupCtx); err != nil {
			log.Print("pelican cleanup: failed")
		}
		cleanupCancel()
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		cleanupTick := time.NewTicker(5 * time.Minute)
		defer cleanupTick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				plans, err := s.repo.ListPlans(ctx)
				if err != nil {
					log.Print("pelican scheduler: plan lookup failed")
					continue
				}
				for _, p := range plans {
					if p.Enabled && p.NextRunAt != nil && !p.NextRunAt.After(time.Now()) {
						_ = s.claimAndRun(ctx, p.ID, false)
					}
				}
			case <-cleanupTick.C:
				cleanupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				if err := s.repo.CleanupDue(cleanupCtx); err != nil {
					log.Print("pelican cleanup: failed")
				}
				cancel()
			}
		}
	}()
}
func (s *PelicanTestService) Stop(c context.Context) error {
	s.mu.Lock()
	s.stopped = true
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.rootCtx = nil
	}
	s.mu.Unlock()
	s.stopOnce.Do(func() { go func() { s.wg.Wait(); close(s.done) }() })
	select {
	case <-s.done:
		return nil
	case <-c.Done():
		return fmt.Errorf("stop pelican tests: %w", c.Err())
	}
}

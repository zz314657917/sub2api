package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"go.uber.org/zap"
)

var (
	aboveTierPricePattern           = regexp.MustCompile(`^(input|output)_cost_per_token_above_(\d+)k_tokens$`)
	openAIGPT61TerraFallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken: 1e-6, OutputCostPerToken: 5e-6,
		InputCostPerTokenPriority: 2e-6, OutputCostPerTokenPriority: 10e-6,
		CacheCreationInputTokenCost: 1.25e-6, CacheCreationInputTokenCostPriority: 2.5e-6,
		CacheReadInputTokenCost: 0.05e-6, CacheReadInputTokenCostPriority: 0.1e-6,
		CacheCreationInputTokenCostExplicit: true, CacheCreationInputTokenCostPriorityExplicit: true,
		LongContextInputTokenThreshold: 272000, LongContextInputCostMultiplier: 2,
		LongContextOutputCostMultiplier: 1.5, LongContextMetadataPresent: true,
		SupportsServiceTier: true, SupportsPromptCaching: true, LiteLLMProvider: "openai", Mode: "chat",
	}
	openAIGPT61SolFallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken: 2e-6, OutputCostPerToken: 10e-6,
		InputCostPerTokenPriority: 4e-6, OutputCostPerTokenPriority: 20e-6,
		CacheCreationInputTokenCost: 2.5e-6, CacheCreationInputTokenCostPriority: 5e-6,
		CacheReadInputTokenCost: 0.1e-6, CacheReadInputTokenCostPriority: 0.2e-6,
		CacheCreationInputTokenCostExplicit: true, CacheCreationInputTokenCostPriorityExplicit: true,
		LongContextInputTokenThreshold: 272000, LongContextInputCostMultiplier: 2,
		LongContextOutputCostMultiplier: 1.5, LongContextMetadataPresent: true,
		SupportsServiceTier: true, SupportsPromptCaching: true, LiteLLMProvider: "openai", Mode: "chat",
	}
	openAIModelDatePattern          = regexp.MustCompile(`-\d{8}$`)
	openAIModelBasePattern          = regexp.MustCompile(`^(gpt-\d+(?:\.\d+)?)(?:-|$)`)
	openAIGPTImage26FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken: 5e-6, CacheReadInputTokenCost: 1.25e-6,
		InputCostPerImageToken: 8e-6, CacheReadInputImageTokenCost: 2e-6,
		OutputCostPerImageToken: 30e-6,
		LiteLLMProvider:         "openai", Mode: "image_generation", SupportsPromptCaching: true,
	}
	openAIGPTImage25FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:       5e-06,
		CacheReadInputTokenCost: 1.25e-06,
		InputCostPerImageToken:  8e-06,
		OutputCostPerImageToken: 3e-05,
		LiteLLMProvider:         "openai",
		Mode:                    "image_generation",
		SupportsPromptCaching:   true,
	}
	openAIGPT54FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:               2.5e-06, // $2.5 per MTok
		OutputCostPerToken:              1.5e-05, // $15 per MTok
		CacheReadInputTokenCost:         2.5e-07, // $0.25 per MTok
		LongContextInputTokenThreshold:  272000,
		LongContextInputCostMultiplier:  2.0,
		LongContextOutputCostMultiplier: 1.5,
		LiteLLMProvider:                 "openai",
		Mode:                            "chat",
		SupportsPromptCaching:           true,
	}
	openAIGPT54MiniFallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:       7.5e-07,
		OutputCostPerToken:      4.5e-06,
		CacheReadInputTokenCost: 7.5e-08,
		LiteLLMProvider:         "openai",
		Mode:                    "chat",
		SupportsPromptCaching:   true,
	}
	openAIGPT54NanoFallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:       2e-07,
		OutputCostPerToken:      1.25e-06,
		CacheReadInputTokenCost: 2e-08,
		LiteLLMProvider:         "openai",
		Mode:                    "chat",
		SupportsPromptCaching:   true,
	}
	openAIGPT63AstraFallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken: 8e-6, OutputCostPerToken: 40e-6,
		InputCostPerTokenPriority: 16e-6, OutputCostPerTokenPriority: 80e-6,
		InputCostPerTokenPriorityExplicit: true, OutputCostPerTokenPriorityExplicit: true,
		CacheCreationInputTokenCost: 10e-6, CacheCreationInputTokenCostPriority: 20e-6,
		CacheCreationInputTokenCostExplicit: true, CacheCreationInputTokenCostPriorityExplicit: true,
		CacheReadInputTokenCost: 0.4e-6, CacheReadInputTokenCostPriority: 0.8e-6,
		CacheReadInputTokenCostExplicit: true, CacheReadInputTokenCostPriorityExplicit: true,
		LongContextInputTokenThreshold: 272_000, LongContextInputCostMultiplier: 2,
		LongContextOutputCostMultiplier: 1.5, LongContextMetadataPresent: true,
		LiteLLMProvider: "openai", Mode: "chat", SupportsPromptCaching: true, SupportsServiceTier: true,
	}
	openAIGPT6AstraFallbackPricing = &LiteLLMModelPricing{
		LongContextMetadataPresent:          true,
		InputCostPerToken:                   1e-05,
		InputCostPerTokenPriority:           2e-05,
		OutputCostPerToken:                  5e-05,
		OutputCostPerTokenPriority:          1e-04,
		CacheCreationInputTokenCost:         1.25e-05,
		CacheCreationInputTokenCostPriority: 2.5e-05,
		CacheReadInputTokenCost:             1e-06,
		CacheReadInputTokenCostPriority:     2e-06,
		LongContextInputTokenThreshold:      272_000,
		LongContextInputCostMultiplier:      2,
		LongContextOutputCostMultiplier:     1.5,
		SupportsServiceTier:                 true,
		LiteLLMProvider:                     "openai",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
	}
	openAIGPT6SolFallbackPricing  = newGPT6SolLunaFallbackLiteLLMPricing(2e-6, 10e-6)
	openAIGPT6LunaFallbackPricing = newGPT6SolLunaFallbackLiteLLMPricing(0.1e-6, 0.5e-6)
	claudeOpus55FallbackPricing   = &LiteLLMModelPricing{
		InputCostPerToken:                   4e-6,
		InputCostPerTokenPriority:           8e-6,
		OutputCostPerToken:                  20e-6,
		OutputCostPerTokenPriority:          40e-6,
		CacheCreationInputTokenCost:         5e-6,
		CacheCreationInputTokenCostPriority: 10e-6,
		CacheCreationInputTokenCostAbove1hr: 8e-6,
		CacheReadInputTokenCost:             0.2e-6,
		CacheReadInputTokenCostPriority:     0.4e-6,
		SupportsServiceTier:                 true,
		LiteLLMProvider:                     "anthropic",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
	}
	openAIGPT56SolFallbackPricing   = newOpenAIGPT56FallbackLiteLLMPricing(5e-6, 30e-6)
	openAIGPT56TerraFallbackPricing = newOpenAIGPT56FallbackLiteLLMPricing(2e-6, 12e-6)
	openAIGPT56LunaFallbackPricing  = newOpenAIGPT56FallbackLiteLLMPricing(0.2e-6, 1.2e-6)
)

func newGPT6SolLunaFallbackLiteLLMPricing(input, output float64) *LiteLLMModelPricing {
	return &LiteLLMModelPricing{
		InputCostPerToken:                           input,
		InputCostPerTokenPriority:                   input * 2,
		OutputCostPerToken:                          output,
		OutputCostPerTokenPriority:                  output * 2,
		CacheCreationInputTokenCost:                 input * 1.25,
		CacheCreationInputTokenCostPriority:         input * 2.5,
		CacheReadInputTokenCost:                     input * 0.1,
		CacheReadInputTokenCostPriority:             input * 0.2,
		CacheCreationInputTokenCostExplicit:         true,
		CacheCreationInputTokenCostPriorityExplicit: true,
		LongContextInputTokenThreshold:              272_000,
		LongContextInputCostMultiplier:              2,
		LongContextOutputCostMultiplier:             1.5,
		SupportsServiceTier:                         true,
		LiteLLMProvider:                             "openai",
		Mode:                                        "chat",
		SupportsPromptCaching:                       true,
	}
}

func newOpenAIGPT56FallbackLiteLLMPricing(inputCostPerToken, outputCostPerToken float64) *LiteLLMModelPricing {
	return &LiteLLMModelPricing{
		InputCostPerToken:                   inputCostPerToken,
		InputCostPerTokenPriority:           inputCostPerToken * 2,
		OutputCostPerToken:                  outputCostPerToken,
		OutputCostPerTokenPriority:          outputCostPerToken * 2,
		CacheCreationInputTokenCost:         inputCostPerToken * 1.25,
		CacheCreationInputTokenCostPriority: inputCostPerToken * 2 * 1.25,
		CacheReadInputTokenCost:             inputCostPerToken * 0.1,
		CacheReadInputTokenCostPriority:     inputCostPerToken * 0.2,
		LongContextInputTokenThreshold:      272000,
		LongContextInputCostMultiplier:      2.0,
		LongContextOutputCostMultiplier:     1.5,
		LiteLLMProvider:                     "openai",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
		SupportsServiceTier:                 true,
	}
}

// LiteLLMModelPricing LiteLLM价格数据结构
// 只保留我们需要的字段，使用指针来处理可能缺失的值
type LiteLLMModelPricing struct {
	InputCostPerTokenPriorityExplicit           bool    `json:"-"`
	OutputCostPerTokenPriorityExplicit          bool    `json:"-"`
	CacheReadInputTokenCostPriorityExplicit     bool    `json:"-"`
	LongContextMetadataPresent                  bool    `json:"-"`
	InputCostPerToken                           float64 `json:"input_cost_per_token"`
	InputCostPerTokenPriority                   float64 `json:"input_cost_per_token_priority"`
	OutputCostPerToken                          float64 `json:"output_cost_per_token"`
	OutputCostPerTokenPriority                  float64 `json:"output_cost_per_token_priority"`
	CacheCreationInputTokenCost                 float64 `json:"cache_creation_input_token_cost"`
	CacheCreationInputTokenCostExplicit         bool    `json:"-"`
	CacheCreationInputTokenCostBatches          float64 `json:"cache_creation_input_token_cost_batches"`
	CacheCreationInputTokenCostFlex             float64 `json:"cache_creation_input_token_cost_flex"`
	CacheCreationInputTokenCostPriority         float64 `json:"cache_creation_input_token_cost_priority"`
	CacheCreationInputTokenCostPriorityExplicit bool    `json:"-"`
	CacheCreationInputTokenCostAbove1hr         float64 `json:"cache_creation_input_token_cost_above_1hr"`
	CacheCreationInputTokenCostAbove1hrExplicit bool    `json:"-"`
	CacheReadInputTokenCost                     float64 `json:"cache_read_input_token_cost"`
	CacheReadInputTokenCostExplicit             bool    `json:"-"`
	CacheReadInputTokenCostPriority             float64 `json:"cache_read_input_token_cost_priority"`
	LongContextInputTokenThreshold              int     `json:"long_context_input_token_threshold,omitempty"`
	LongContextInputCostMultiplier              float64 `json:"long_context_input_cost_multiplier,omitempty"`
	LongContextOutputCostMultiplier             float64 `json:"long_context_output_cost_multiplier,omitempty"`
	SupportsServiceTier                         bool    `json:"supports_service_tier"`
	LiteLLMProvider                             string  `json:"litellm_provider"`
	Mode                                        string  `json:"mode"`
	SupportsPromptCaching                       bool    `json:"supports_prompt_caching"`
	InputCostPerImage                           float64 `json:"input_cost_per_image"`
	OutputCostPerImageExplicit                  bool    `json:"-"`
	OutputCostPerImage                          float64 `json:"output_cost_per_image"`       // 图片生成模型每张图片价格
	OutputCostPerImageToken                     float64 `json:"output_cost_per_image_token"` // 图片输出 token 价格
	InputCostPerImageToken                      float64 `json:"input_cost_per_image_token"`  // 图片输入 token 价格（如 gpt-image-2 图片编辑）
	CacheReadInputImageTokenCost                float64 `json:"cache_read_input_image_token_cost"`
	CacheStorageCostPerTokenPerHour             float64 `json:"cache_storage_cost_per_token_per_hour"`

	// TokenPricingAbsent 表示源数据中 input/output token 价格均缺失（仅有图片价）。
	// 此类条目只可用于图片计费，token 计费必须回退到 fallback 或 fail-closed，
	// 否则 token 流量会被按 $0 计费。零值（false）表示条目具备 token 价格。
	TokenPricingAbsent bool `json:"-"`
}

// PricingRemoteClient 远程价格数据获取接口
type PricingRemoteClient interface {
	FetchPricingJSON(ctx context.Context, url string) ([]byte, error)
	FetchHashText(ctx context.Context, url string) (string, error)
}

// LiteLLMRawEntry 用于解析原始JSON数据
type LiteLLMRawEntry struct {
	InputCostPerToken                   *float64 `json:"input_cost_per_token"`
	InputCostPerTokenPriority           *float64 `json:"input_cost_per_token_priority"`
	OutputCostPerToken                  *float64 `json:"output_cost_per_token"`
	OutputCostPerTokenPriority          *float64 `json:"output_cost_per_token_priority"`
	CacheCreationInputTokenCost         *float64 `json:"cache_creation_input_token_cost"`
	CacheCreationInputTokenCostBatches  *float64 `json:"cache_creation_input_token_cost_batches"`
	CacheCreationInputTokenCostFlex     *float64 `json:"cache_creation_input_token_cost_flex"`
	CacheCreationInputTokenCostPriority *float64 `json:"cache_creation_input_token_cost_priority"`
	CacheCreationInputTokenCostAbove1hr *float64 `json:"cache_creation_input_token_cost_above_1hr"`
	CacheReadInputTokenCost             *float64 `json:"cache_read_input_token_cost"`
	CacheReadInputTokenCostPriority     *float64 `json:"cache_read_input_token_cost_priority"`
	LongContextInputTokenThreshold      *int     `json:"long_context_input_token_threshold"`
	LongContextInputCostMultiplier      *float64 `json:"long_context_input_cost_multiplier"`
	LongContextOutputCostMultiplier     *float64 `json:"long_context_output_cost_multiplier"`
	SupportsServiceTier                 bool     `json:"supports_service_tier"`
	LiteLLMProvider                     string   `json:"litellm_provider"`
	Mode                                string   `json:"mode"`
	SupportsPromptCaching               bool     `json:"supports_prompt_caching"`
	InputCostPerImage                   *float64 `json:"input_cost_per_image"`
	OutputCostPerImage                  *float64 `json:"output_cost_per_image"`
	OutputCostPerImageToken             *float64 `json:"output_cost_per_image_token"`
	InputCostPerImageToken              *float64 `json:"input_cost_per_image_token"`
	CacheReadInputImageTokenCost        *float64 `json:"cache_read_input_image_token_cost"`
	CacheStorageCostPerTokenPerHour     *float64 `json:"cache_storage_cost_per_token_per_hour"`
}

// PricingService 动态价格服务
type PricingService struct {
	cfg          *config.Config
	remoteClient PricingRemoteClient
	mu           sync.RWMutex
	pricingData  map[string]*LiteLLMModelPricing
	lastUpdated  time.Time
	localHash    string

	updateCtx  context.Context
	stopUpdate context.CancelFunc
	wg         sync.WaitGroup
}

// NewPricingService 创建价格服务
func NewPricingService(cfg *config.Config, remoteClient PricingRemoteClient) *PricingService {
	updateCtx, stopUpdate := context.WithCancel(context.Background())
	s := &PricingService{
		cfg:          cfg,
		remoteClient: remoteClient,
		pricingData:  make(map[string]*LiteLLMModelPricing),
		updateCtx:    updateCtx,
		stopUpdate:   stopUpdate,
	}
	return s
}

// Initialize 初始化价格服务
func (s *PricingService) Initialize() error {
	// 确保数据目录存在
	if err := os.MkdirAll(s.cfg.Pricing.DataDir, 0755); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Failed to create data directory: %v", err)
	}

	// 首次加载价格数据
	initialHashCheck, err := s.loadInitialPricing()
	if err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Initial load failed, using fallback: %v", err)
		if err := s.useFallbackPricing(); err != nil {
			return fmt.Errorf("failed to load pricing data: %w", err)
		}
	}

	s.mu.RLock()
	modelCount := len(s.pricingData)
	s.mu.RUnlock()
	logger.LegacyPrintf("service.pricing", "[Pricing] Service initialized with %d models", modelCount)
	s.startUpdateScheduler(initialHashCheck)
	return nil
}

// Stop 停止价格服务
func (s *PricingService) Stop() {
	s.stopUpdate()
	s.wg.Wait()
	logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Service stopped")
}

// startUpdateScheduler 启动定时更新调度器
func (s *PricingService) startUpdateScheduler(initialHashCheck bool) {
	if s == nil || s.cfg == nil || strings.TrimSpace(s.cfg.Pricing.RemoteURL) == "" {
		logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Remote sync disabled: pricing remote URL is empty")
		return
	}

	// 定期检查哈希更新
	hashInterval := time.Duration(s.cfg.Pricing.HashCheckIntervalMinutes) * time.Minute
	if hashInterval < time.Minute {
		hashInterval = 10 * time.Minute
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		update := func() {
			if s.updateCtx.Err() != nil {
				return
			}
			if err := s.syncWithRemote(s.updateCtx); err != nil && s.updateCtx.Err() == nil {
				logger.LegacyPrintf("service.pricing", "[Pricing] Sync failed: %v", err)
			}
		}
		if initialHashCheck {
			update()
		}
		ticker := time.NewTicker(hashInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				update()
			case <-s.updateCtx.Done():
				return
			}
		}
	}()

	logger.LegacyPrintf("service.pricing", "[Pricing] Update scheduler started (check every %v)", hashInterval)
}

// loadInitialPricing reports whether a usable local file needs a background hash check.
func (s *PricingService) loadInitialPricing() (bool, error) {
	pricingFile := s.getPricingFilePath()
	if err := s.loadPricingData(pricingFile); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Failed to load local file, downloading: %v", err)
		return false, s.downloadPricingData(context.Background())
	}
	if s.cfg.Pricing.HashURL != "" {
		return true, nil
	}

	// Without a hash URL, retain the startup file-age check.
	info, err := os.Stat(pricingFile)
	if err != nil {
		return false, nil
	}
	if fileAge := time.Since(info.ModTime()); fileAge > time.Duration(s.cfg.Pricing.UpdateIntervalHours)*time.Hour {
		logger.LegacyPrintf("service.pricing", "[Pricing] Local file is %v old, updating...", fileAge.Round(time.Hour))
		if err := s.downloadPricingData(context.Background()); err != nil {
			logger.LegacyPrintf("service.pricing", "[Pricing] Download failed, using existing file: %v", err)
		}
	}
	return false, nil
}

// syncWithRemote 与远程同步（基于哈希校验）
func (s *PricingService) syncWithRemote(ctx context.Context) error {
	// 如果配置了哈希URL，从远程获取哈希进行比对
	if s.cfg.Pricing.HashURL != "" {
		remoteHash, err := s.fetchRemoteHash(ctx)
		if err != nil {
			logger.LegacyPrintf("service.pricing", "[Pricing] Failed to fetch remote hash: %v", err)
			return nil // 哈希获取失败不影响正常使用
		}

		s.mu.RLock()
		localHash := s.localHash
		s.mu.RUnlock()

		if localHash == "" || remoteHash != localHash {
			logger.LegacyPrintf("service.pricing", "[Pricing] Remote hash differs (local=%s remote=%s), downloading new version...",
				localHash[:min(8, len(localHash))], remoteHash[:min(8, len(remoteHash))])
			return s.downloadPricingData(ctx)
		}
		logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Hash check passed, no update needed")
		return nil
	}

	// 没有哈希URL时，基于时间检查
	pricingFile := s.getPricingFilePath()
	info, err := os.Stat(pricingFile)
	if err != nil {
		return s.downloadPricingData(ctx)
	}

	fileAge := time.Since(info.ModTime())
	maxAge := time.Duration(s.cfg.Pricing.UpdateIntervalHours) * time.Hour

	if fileAge > maxAge {
		logger.LegacyPrintf("service.pricing", "[Pricing] File is %v old, downloading...", fileAge.Round(time.Hour))
		return s.downloadPricingData(ctx)
	}

	return nil
}

// downloadPricingData 从远程下载价格数据
func (s *PricingService) downloadPricingData(ctx context.Context) error {
	remoteURL, err := s.validatePricingURL(s.cfg.Pricing.RemoteURL)
	if err != nil {
		return err
	}
	logger.LegacyPrintf("service.pricing", "[Pricing] Downloading from %s", remoteURL)

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// 获取远程哈希；只有与下载正文一致时才可作为同步锚点。
	var remoteHash string
	if strings.TrimSpace(s.cfg.Pricing.HashURL) != "" {
		remoteHash, err = s.fetchRemoteHash(ctx)
		if err != nil {
			logger.LegacyPrintf("service.pricing", "[Pricing] Failed to fetch remote hash (continuing): %v", err)
		}
	}

	body, err := s.remoteClient.FetchPricingJSON(ctx, remoteURL)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	// 哈希校验：不匹配时仅告警，不阻止更新
	// 远程哈希文件可能与数据文件不同步（如维护者更新了数据但未更新哈希文件）
	dataHash := sha256.Sum256(body)
	dataHashStr := hex.EncodeToString(dataHash[:])
	if remoteHash != "" && !strings.EqualFold(remoteHash, dataHashStr) {
		logger.LegacyPrintf("service.pricing", "[Pricing] Hash mismatch warning: remote=%s data=%s (hash file may be out of sync)",
			remoteHash[:min(8, len(remoteHash))], dataHashStr[:8])
	}

	// 解析JSON数据（使用灵活的解析方式）
	data, err := s.parsePricingData(body)
	if err != nil {
		return fmt.Errorf("parse pricing data: %w", err)
	}

	// 保存到本地文件
	pricingFile := s.getPricingFilePath()
	if err := os.WriteFile(pricingFile, body, 0644); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Failed to save file: %v", err)
	}

	// Never acknowledge a remote version whose body was not downloaded.
	// Retaining the body hash on mismatch makes the next sync retry.
	syncHash := dataHashStr
	if remoteHash != "" && strings.EqualFold(remoteHash, dataHashStr) {
		syncHash = remoteHash
	}
	hashFile := s.getHashFilePath()
	if err := os.WriteFile(hashFile, []byte(syncHash+"\n"), 0644); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Failed to save hash: %v", err)
	}

	// 更新内存数据
	s.mu.Lock()
	s.pricingData = data
	s.lastUpdated = time.Now()
	s.localHash = syncHash
	s.mu.Unlock()

	logger.LegacyPrintf("service.pricing", "[Pricing] Downloaded %d models successfully", len(data))
	return nil
}

// parsePricingData 解析价格数据（处理各种格式）
func (s *PricingService) parsePricingData(body []byte) (map[string]*LiteLLMModelPricing, error) {
	// 首先解析为 map[string]json.RawMessage
	var rawData map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawData); err != nil {
		return nil, fmt.Errorf("parse raw JSON: %w", err)
	}

	result := make(map[string]*LiteLLMModelPricing)
	skipped := 0

	for modelName, rawEntry := range rawData {
		// 跳过 sample_spec 等文档条目
		if modelName == "sample_spec" {
			continue
		}

		// 尝试解析每个条目
		var entry LiteLLMRawEntry
		if err := json.Unmarshal(rawEntry, &entry); err != nil {
			skipped++
			continue
		}

		// 只保留有有效价格的条目
		if entry.InputCostPerToken == nil && entry.OutputCostPerToken == nil && entry.InputCostPerImage == nil && entry.OutputCostPerImage == nil && entry.OutputCostPerImageToken == nil && entry.InputCostPerImageToken == nil {
			continue
		}

		pricing := &LiteLLMModelPricing{
			LiteLLMProvider:       entry.LiteLLMProvider,
			Mode:                  entry.Mode,
			SupportsPromptCaching: entry.SupportsPromptCaching,
			SupportsServiceTier:   entry.SupportsServiceTier,
			TokenPricingAbsent:    entry.InputCostPerToken == nil && entry.OutputCostPerToken == nil,
		}

		if entry.InputCostPerToken != nil {
			pricing.InputCostPerToken = *entry.InputCostPerToken
		}
		if entry.InputCostPerTokenPriority != nil {
			pricing.InputCostPerTokenPriority = *entry.InputCostPerTokenPriority
			pricing.InputCostPerTokenPriorityExplicit = true
		}
		if entry.OutputCostPerToken != nil {
			pricing.OutputCostPerToken = *entry.OutputCostPerToken
		}
		if entry.OutputCostPerTokenPriority != nil {
			pricing.OutputCostPerTokenPriority = *entry.OutputCostPerTokenPriority
			pricing.OutputCostPerTokenPriorityExplicit = true
		}
		if entry.CacheCreationInputTokenCost != nil {
			pricing.CacheCreationInputTokenCost = *entry.CacheCreationInputTokenCost
			pricing.CacheCreationInputTokenCostExplicit = true
		}
		if entry.CacheCreationInputTokenCostBatches != nil {
			pricing.CacheCreationInputTokenCostBatches = *entry.CacheCreationInputTokenCostBatches
		}
		if entry.CacheCreationInputTokenCostFlex != nil {
			pricing.CacheCreationInputTokenCostFlex = *entry.CacheCreationInputTokenCostFlex
		}
		if entry.CacheCreationInputTokenCostPriority != nil {
			pricing.CacheCreationInputTokenCostPriority = *entry.CacheCreationInputTokenCostPriority
			pricing.CacheCreationInputTokenCostPriorityExplicit = true
		}
		if entry.CacheCreationInputTokenCostAbove1hr != nil {
			pricing.CacheCreationInputTokenCostAbove1hr = *entry.CacheCreationInputTokenCostAbove1hr
			pricing.CacheCreationInputTokenCostAbove1hrExplicit = true
		}
		if entry.CacheReadInputTokenCost != nil {
			pricing.CacheReadInputTokenCost = *entry.CacheReadInputTokenCost
			pricing.CacheReadInputTokenCostExplicit = true
		}
		if entry.CacheReadInputTokenCostPriority != nil {
			pricing.CacheReadInputTokenCostPriority = *entry.CacheReadInputTokenCostPriority
			pricing.CacheReadInputTokenCostPriorityExplicit = true
		}
		if entry.LongContextInputTokenThreshold != nil {
			pricing.LongContextInputTokenThreshold = *entry.LongContextInputTokenThreshold
		}
		if entry.LongContextInputCostMultiplier != nil {
			pricing.LongContextInputCostMultiplier = *entry.LongContextInputCostMultiplier
		}
		if entry.LongContextOutputCostMultiplier != nil {
			pricing.LongContextOutputCostMultiplier = *entry.LongContextOutputCostMultiplier
		}
		if entry.InputCostPerImage != nil {
			pricing.InputCostPerImage = *entry.InputCostPerImage
		}
		if entry.OutputCostPerImage != nil {
			pricing.OutputCostPerImage = *entry.OutputCostPerImage
			pricing.OutputCostPerImageExplicit = true
		}
		if entry.OutputCostPerImageToken != nil {
			pricing.OutputCostPerImageToken = *entry.OutputCostPerImageToken
		}
		if entry.InputCostPerImageToken != nil {
			pricing.InputCostPerImageToken = *entry.InputCostPerImageToken
		}
		if entry.CacheReadInputImageTokenCost != nil {
			pricing.CacheReadInputImageTokenCost = *entry.CacheReadInputImageTokenCost
		}
		if entry.CacheStorageCostPerTokenPerHour != nil {
			pricing.CacheStorageCostPerTokenPerHour = *entry.CacheStorageCostPerTokenPerHour
		}
		pricing.LongContextMetadataPresent = entry.LongContextInputTokenThreshold != nil ||
			entry.LongContextInputCostMultiplier != nil || entry.LongContextOutputCostMultiplier != nil
		if !pricing.LongContextMetadataPresent {
			deriveLongContextFromAboveTierFields(rawEntry, pricing)
		}

		result[modelName] = pricing
	}

	if skipped > 0 {
		logger.LegacyPrintf("service.pricing", "[Pricing] Skipped %d invalid entries", skipped)
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("no valid pricing entries found")
	}

	return result, nil
}

// Standard input/output above fields form one ladder at the smallest threshold.
// Presence suppresses family defaults even when neither side raises the price.
func deriveLongContextFromAboveTierFields(rawEntry json.RawMessage, pricing *LiteLLMModelPricing) {
	var fields map[string]json.RawMessage
	if pricing == nil || pricing.LongContextMetadataPresent || json.Unmarshal(rawEntry, &fields) != nil {
		return
	}
	type tier struct{ input, output float64 }
	tiers := make(map[int]tier)
	for key, raw := range fields {
		match := aboveTierPricePattern.FindStringSubmatch(key)
		if match == nil {
			continue
		}
		k, err := strconv.Atoi(match[2])
		if err != nil || k <= 0 || k > int(^uint(0)>>1)/1000 {
			continue
		}
		var price float64
		if json.Unmarshal(raw, &price) != nil || string(raw) == "null" {
			continue
		}
		threshold := k * 1000
		entry := tiers[threshold]
		if match[1] == "input" {
			entry.input = price
		} else {
			entry.output = price
		}
		tiers[threshold] = entry
	}
	threshold := 0
	for value := range tiers {
		if threshold == 0 || value < threshold {
			threshold = value
		}
	}
	if threshold == 0 {
		return
	}
	entry := tiers[threshold]
	pricing.LongContextMetadataPresent = true
	pricing.LongContextInputTokenThreshold = threshold
	pricing.LongContextInputCostMultiplier = 1
	pricing.LongContextOutputCostMultiplier = 1
	if pricing.InputCostPerToken > 0 && entry.input > pricing.InputCostPerToken {
		pricing.LongContextInputCostMultiplier = entry.input / pricing.InputCostPerToken
	}
	if pricing.OutputCostPerToken > 0 && entry.output > pricing.OutputCostPerToken {
		pricing.LongContextOutputCostMultiplier = entry.output / pricing.OutputCostPerToken
	}
}

// loadPricingData 从本地文件加载价格数据
func (s *PricingService) loadPricingData(filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read file failed: %w", err)
	}

	// 使用灵活的解析方式
	pricingData, err := s.parsePricingData(data)
	if err != nil {
		return fmt.Errorf("parse pricing data: %w", err)
	}

	// 计算哈希
	hash := sha256.Sum256(data)
	hashStr := hex.EncodeToString(hash[:])

	s.mu.Lock()
	s.pricingData = pricingData
	s.localHash = hashStr

	info, _ := os.Stat(filePath)
	if info != nil {
		s.lastUpdated = info.ModTime()
	} else {
		s.lastUpdated = time.Now()
	}
	s.mu.Unlock()

	logger.LegacyPrintf("service.pricing", "[Pricing] Loaded %d models from %s", len(pricingData), filePath)
	return nil
}

// useFallbackPricing 使用回退价格文件
func (s *PricingService) useFallbackPricing() error {
	fallbackFile := s.cfg.Pricing.FallbackFile

	if _, err := os.Stat(fallbackFile); os.IsNotExist(err) {
		return fmt.Errorf("fallback file not found: %s", fallbackFile)
	}

	logger.LegacyPrintf("service.pricing", "[Pricing] Using fallback file: %s", fallbackFile)

	// 复制到数据目录
	data, err := os.ReadFile(fallbackFile)
	if err != nil {
		return fmt.Errorf("read fallback failed: %w", err)
	}

	pricingFile := s.getPricingFilePath()
	if err := os.WriteFile(pricingFile, data, 0644); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Failed to copy fallback: %v", err)
	}

	return s.loadPricingData(fallbackFile)
}

// fetchRemoteHash 从远程获取哈希值
func (s *PricingService) fetchRemoteHash(ctx context.Context) (string, error) {
	hashURL, err := s.validatePricingURL(s.cfg.Pricing.HashURL)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	hash, err := s.remoteClient.FetchHashText(ctx, hashURL)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(hash), nil
}

func (s *PricingService) validatePricingURL(raw string) (string, error) {
	if s.cfg != nil && !s.cfg.Security.URLAllowlist.Enabled {
		normalized, err := urlvalidator.ValidateURLFormat(raw, s.cfg.Security.URLAllowlist.AllowInsecureHTTP)
		if err != nil {
			return "", fmt.Errorf("invalid pricing url: %w", err)
		}
		return normalized, nil
	}
	normalized, err := urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     s.cfg.Security.URLAllowlist.PricingHosts,
		RequireAllowlist: true,
		AllowPrivate:     s.cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
	if err != nil {
		return "", fmt.Errorf("invalid pricing url: %w", err)
	}
	return normalized, nil
}

// GetModelPricing 获取模型价格（带模糊匹配）
// newModelPricingKey is pricing-only normalization. Unknown suffixes of these
// families must not fall through to an older Claude/Grok card.
func newModelPricingKey(model string) (string, bool) {
	model = strings.ToLower(strings.TrimSpace(model))
	model = normalizeModelNameForPricing(model)
	for _, prefix := range []string{"anthropic/", "google/", "antigravity/", "xai/", "x-ai/", "grok/"} {
		model = strings.TrimPrefix(model, prefix)
	}
	model = strings.ReplaceAll(model, "5.5", "5-5")
	geminiModel := geminiOfflinePriceBase(model)
	switch geminiModel {
	case "gemini-helium", "gemini-4-neon", "gemini-3.5-flash-lite":
		return geminiModel, true
	}
	if model == "gemini-4-argon-cyber" {
		return "gemini-4-argon-cyber-permissive", true
	}
	reserved := false
	for _, base := range []string{"grok-4.7-fast", "grok-4.7-build-fast",
		"gemini-3.6-flash", "gemini-3.7-flash", "gemini-3.8-flash",
		"gemini-4-argon-cyber-permissive", "gemini-4-argon", "gemini-4-carbon", "gemini-4-hydrogen",
		"claude-sonnet-5-5", "claude-haiku-5-5", "claude-opus-5-5"} {
		if !strings.HasPrefix(model, base) {
			continue
		}
		reserved = true
		suffix := strings.TrimPrefix(model, base)
		known := suffix == ""
		if strings.HasPrefix(base, "gemini-") && base != "gemini-4-hydrogen" {
			known = known || suffix == "-low" || suffix == "-medium" || suffix == "-high" || suffix == "-tiered"
		}
		if strings.HasPrefix(base, "claude-") {
			known = known || suffix == "-low" || suffix == "-medium" || suffix == "-high" || suffix == "-thinking" ||
				(len(suffix) == 9 && suffix[0] == '-' && isNumeric(suffix[1:]))
		}
		if known {
			if base == "grok-4.7-build-fast" {
				base = "grok-4.7-fast"
			}
			return base, true
		}
	}
	return "", reserved
}

// These finite cards come from the pinned upstream catalog audit. Flash
// 3.6/3.7/3.8 promotional prices through Dec 31 2026 are constants, not scheduled
// repricing. No unproven 3.7/3.8 priority card is inferred.
func newModelStaticPricing(key string) *LiteLLMModelPricing {
	p := &LiteLLMModelPricing{Mode: "chat", SupportsPromptCaching: true}
	switch key {
	case "grok-4.7-fast":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = 4e-6, 12e-6, 1e-6
		p.LongContextInputTokenThreshold, p.LongContextInputCostMultiplier, p.LongContextOutputCostMultiplier = 200000, 1.5, 1.5
		p.LongContextMetadataPresent, p.LiteLLMProvider = true, "xai"
	case "gemini-3.6-flash", "gemini-3.7-flash", "gemini-3.8-flash":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = .75e-6, 3.75e-6, .075e-6
		p.LongContextMetadataPresent = true
		if key == "gemini-3.6-flash" {
			p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = 1.35e-6, 6.75e-6, .135e-6
		}
	case "gemini-4-argon", "gemini-4-carbon", "gemini-4-argon-cyber-permissive":
		// One rate covers all prompt lengths; Priority is 1.8x standard.
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = 4e-6, 20e-6, .2e-6
		p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = 7.2e-6, 36e-6, .36e-6
		p.LongContextMetadataPresent = true
		if key == "gemini-4-carbon" {
			p.LiteLLMProvider = "gemini"
		}
	case "gemini-4-hydrogen", "gemini-helium":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = 1.5e-6, 7.5e-6, .075e-6
		p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = 2.7e-6, 13.5e-6, .135e-6
		p.LongContextMetadataPresent, p.LiteLLMProvider = true, "gemini"
	case "gemini-4-neon":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = 3e-6, 15e-6, .15e-6
		p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = 5.4e-6, 27e-6, .27e-6
		p.LongContextMetadataPresent, p.LiteLLMProvider = true, "gemini"
	case "gemini-3.5-flash-lite":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = .3e-6, 2.5e-6, .03e-6
		p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = .54e-6, 4.5e-6, .054e-6
		p.LongContextMetadataPresent, p.LiteLLMProvider = true, "gemini"
	case "claude-sonnet-5-5":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = 2e-6, 10e-6, .1e-6
		p.CacheCreationInputTokenCost, p.CacheCreationInputTokenCostAbove1hr = 2.5e-6, 4e-6
	case "claude-haiku-5-5":
		p.InputCostPerToken, p.OutputCostPerToken, p.CacheReadInputTokenCost = .1e-6, .5e-6, .01e-6
		p.CacheCreationInputTokenCost, p.CacheCreationInputTokenCostAbove1hr = .125e-6, .2e-6
		p.LongContextInputTokenThreshold, p.LongContextInputCostMultiplier, p.LongContextOutputCostMultiplier = 100000, 5, 5
		p.LongContextMetadataPresent = true
	case "claude-opus-5-5":
		*p = *claudeOpus55FallbackPricing
	default:
		return nil
	}
	if strings.HasPrefix(key, "claude-") {
		p.CacheCreationInputTokenCostExplicit, p.CacheCreationInputTokenCostAbove1hrExplicit, p.CacheReadInputTokenCostExplicit = true, true, true
	}
	return p
}

// Complete only absent known fields; explicit zero fields are retained.
func supplementNewModelPricing(p *LiteLLMModelPricing, key string) *LiteLLMModelPricing {
	known := newModelStaticPricing(key)
	if p == nil {
		return known
	}
	copy := *p
	if !copy.CacheCreationInputTokenCostExplicit && copy.CacheCreationInputTokenCost == 0 {
		copy.CacheCreationInputTokenCost = copy.InputCostPerToken * known.CacheCreationInputTokenCost / known.InputCostPerToken
	}
	if !copy.CacheCreationInputTokenCostAbove1hrExplicit && copy.CacheCreationInputTokenCostAbove1hr == 0 {
		copy.CacheCreationInputTokenCostAbove1hr = copy.InputCostPerToken * known.CacheCreationInputTokenCostAbove1hr / known.InputCostPerToken
	}
	if !copy.CacheReadInputTokenCostExplicit && copy.CacheReadInputTokenCost == 0 {
		copy.CacheReadInputTokenCost = copy.InputCostPerToken * known.CacheReadInputTokenCost / known.InputCostPerToken
	}
	if !copy.InputCostPerTokenPriorityExplicit && copy.InputCostPerTokenPriority == 0 {
		copy.InputCostPerTokenPriority = copy.InputCostPerToken * known.InputCostPerTokenPriority / known.InputCostPerToken
		copy.InputCostPerTokenPriorityExplicit = known.InputCostPerTokenPriority > 0
	}
	if !copy.OutputCostPerTokenPriorityExplicit && copy.OutputCostPerTokenPriority == 0 {
		copy.OutputCostPerTokenPriority = copy.OutputCostPerToken * known.OutputCostPerTokenPriority / known.OutputCostPerToken
		copy.OutputCostPerTokenPriorityExplicit = known.OutputCostPerTokenPriority > 0
	}
	if !copy.CacheReadInputTokenCostPriorityExplicit && copy.CacheReadInputTokenCostPriority == 0 {
		copy.CacheReadInputTokenCostPriority = copy.CacheReadInputTokenCost * known.CacheReadInputTokenCostPriority / known.CacheReadInputTokenCost
		copy.CacheReadInputTokenCostPriorityExplicit = known.CacheReadInputTokenCostPriority > 0
	}
	if !copy.CacheCreationInputTokenCostPriorityExplicit && copy.CacheCreationInputTokenCostPriority == 0 {
		copy.CacheCreationInputTokenCostPriority = copy.InputCostPerToken * known.CacheCreationInputTokenCostPriority / known.InputCostPerToken
		copy.CacheCreationInputTokenCostPriorityExplicit = known.CacheCreationInputTokenCostPriority > 0
	}
	if !copy.LongContextMetadataPresent {
		copy.LongContextMetadataPresent = known.LongContextMetadataPresent
		copy.LongContextInputTokenThreshold = known.LongContextInputTokenThreshold
		copy.LongContextInputCostMultiplier = known.LongContextInputCostMultiplier
		copy.LongContextOutputCostMultiplier = known.LongContextOutputCostMultiplier
	}
	if copy.LiteLLMProvider == "" {
		copy.LiteLLMProvider = known.LiteLLMProvider
	}
	return &copy
}

func (s *PricingService) GetModelPricing(modelName string) *LiteLLMModelPricing {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if modelName == "" {
		return nil
	}

	// 标准化模型名称（同时兼容 "models/xxx"、VertexAI 资源名等前缀）
	modelLower := strings.ToLower(strings.TrimSpace(modelName))
	if known, reserved := kimi31ProPricingKey(modelLower); reserved {
		if known {
			return kimi31ProDefaultPricing()
		}
		return nil
	}
	lookupCandidates := s.buildModelLookupCandidates(modelLower)
	key, reserved := newModelPricingKey(modelLower)
	if reserved {
		if p, ok := s.pricingData[modelLower]; ok {
			return p
		}
		if key == "" {
			return nil
		}
		// Literal normalized aliases precede the canonical base card.
		for _, candidate := range lookupCandidates {
			if p, ok := s.pricingData[candidate]; ok {
				return p
			}
		}
		if p := s.pricingData[key]; p != nil {
			return p
		}
		return newModelStaticPricing(key)
	}

	// 1. 精确匹配
	if pricing, ok := s.pricingData[modelLower]; ok {
		return pricing
	}
	for _, candidate := range lookupCandidates {
		if candidate == "" {
			continue
		}
		if pricing, ok := s.pricingData[candidate]; ok {
			return pricing
		}
	}

	if pricing, reserved := geminiUpstreamDefaultPricing(modelLower); reserved {
		return pricing
	}

	// 2. 处理常见的模型名称变体
	// claude-opus-4-5-20251101 -> claude-opus-4.5-20251101
	for _, candidate := range lookupCandidates {
		normalized := strings.ReplaceAll(candidate, "-4-5-", "-4.5-")
		if pricing, ok := s.pricingData[normalized]; ok {
			return pricing
		}
	}

	// 3. 尝试模糊匹配（去掉版本号后缀）
	// claude-opus-4-5-20251101 -> claude-opus-4.5
	baseName := s.extractBaseName(lookupCandidates[0])
	for key, pricing := range s.pricingData {
		keyBase := s.extractBaseName(strings.ToLower(key))
		if keyBase == baseName {
			return pricing
		}
	}

	// 4. 基于模型系列匹配（Claude）
	if pricing := s.matchByModelFamily(lookupCandidates[0]); pricing != nil {
		return pricing
	}

	// 5. OpenAI 模型回退策略
	if strings.HasPrefix(lookupCandidates[0], "gpt-") {
		return s.matchOpenAIModel(lookupCandidates[0])
	}

	return nil
}

func (s *PricingService) buildModelLookupCandidates(modelLower string) []string {
	// Prefer canonical model name first (this also improves billing compatibility with "models/xxx").
	normalized := normalizeModelNameForPricing(modelLower)
	candidates := []string{normalized, modelLower}
	if base := openai.GPT63ModelID(normalized); base != "" {
		// Keep exact route and snapshot prices ahead of the base, never legacy Astra.
		return append(candidates, lastSegment(modelLower), base)
	}
	if isOpenAIGPT6AstraPricingModel(normalized) {
		candidates = append(candidates, "gpt-6-astra")
	}
	if known := normalizeKnownOpenAICodexModel(normalized); known == "gpt-6.1-sol" ||
		known == "gpt-6-astra" || known == "gpt-6-sol" || known == "gpt-6-luna" {
		candidates = append(candidates, known)
	}
	if normalized == "gemini-3.1-pro" {
		candidates = append(candidates, "gemini-3.1-pro-preview")
	}
	if grok := normalizeGrokProviderModel(modelLower); grok == "grok-4.7" || grok == "grok-4.7-latest" {
		candidates = append(candidates, "grok-4.7")
	}
	for _, candidate := range []string{normalized, modelLower} {
		if strings.HasPrefix(candidate, "claude-") {
			candidates = append(candidates, strings.ReplaceAll(candidate, ".", "-"))
		}
	}
	candidates = append(candidates,
		strings.TrimPrefix(modelLower, "models/"),
		lastSegment(modelLower),
		lastSegment(strings.TrimPrefix(modelLower, "models/")),
	)

	geminiRoute := lastSegment(normalized)
	if base := geminiOfflinePriceBase(geminiRoute); base != geminiRoute {
		// Keep literal route and tier cards ahead of their base card.
		candidates = append(candidates, base)
	}

	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	if len(out) == 0 {
		return []string{modelLower}
	}
	return out
}

func normalizeModelNameForPricing(model string) string {
	// Common Gemini/VertexAI forms:
	// - models/gemini-2.0-flash-exp
	// - publishers/google/models/gemini-2.5-pro
	// - projects/.../locations/.../publishers/google/models/gemini-2.5-pro
	model = strings.TrimSpace(model)
	model = strings.TrimLeft(model, "/")
	model = strings.TrimPrefix(model, "models/")
	model = strings.TrimPrefix(model, "publishers/google/models/")

	if idx := strings.LastIndex(model, "/publishers/google/models/"); idx != -1 {
		model = model[idx+len("/publishers/google/models/"):]
	}
	if idx := strings.LastIndex(model, "/models/"); idx != -1 {
		model = model[idx+len("/models/"):]
	}

	model = strings.TrimLeft(model, "/")
	if canonical := canonicalizeOpenAIModelAliasSpelling(model); canonical != "" {
		if canonical == "gpt-6" {
			return "gpt-6-astra"
		}
		return canonical
	}
	return model
}

// geminiOfflinePriceBase maps only named routes, plus the pinned upstream
// thinking tiers for Helium and Neon. It does not infer unknown variants.
func geminiOfflinePriceBase(model string) string {
	for _, tier := range []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"} {
		base := strings.TrimSuffix(model, tier)
		switch base {
		case "gemini-helium", "gemini-4-helium", "gemini-4-neon":
			model = base
		}
	}
	switch model {
	case "gemini-4-helium", "gemini-4-helium-eap":
		return "gemini-helium"
	case "gemini-3-pro-high", "gemini-3-pro-low":
		return "gemini-3-pro-preview"
	case "gemini-pro-agent":
		return "gemini-3.1-pro-preview"
	case "gemini-2.5-flash-thinking":
		return "gemini-2.5-flash"
	case "gemini-2.5-flash-image-preview":
		return "gemini-2.5-flash-image"
	default:
		return model
	}
}

func lastSegment(model string) string {
	if idx := strings.LastIndex(model, "/"); idx != -1 {
		return model[idx+1:]
	}
	return model
}

// extractBaseName 提取基础模型名称（去掉日期版本号）
func (s *PricingService) extractBaseName(model string) string {
	// 移除日期后缀 (如 -20251101, -20241022)
	parts := strings.Split(model, "-")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		// 跳过看起来像日期的部分（8位数字）
		if len(part) == 8 && isNumeric(part) {
			continue
		}
		// 跳过版本号（如 v1:0）
		if strings.Contains(part, ":") {
			continue
		}
		result = append(result, part)
	}
	return strings.Join(result, "-")
}

// matchByModelFamily 基于模型系列匹配
func (s *PricingService) matchByModelFamily(model string) *LiteLLMModelPricing {
	if claude.IsOpus55(model) {
		if pricing, ok := s.pricingData["claude-opus-5-5"]; ok {
			return pricing
		}
		return claudeOpus55FallbackPricing
	}
	// modelFamily 定义一个模型系列的匹配和定价查找规则。
	type modelFamily struct {
		name    string   // 系列名称
		match   []string // 用于将模型归类到此系列的模式（strings.Contains 匹配）
		pricing []string // 用于在定价数据中查找价格的模式（nil 则复用 match；可包含低版本 fallback）
	}

	// 按特异性降序排列：高版本号在前，避免 "claude-opus-4"（opus-4 系列）
	// 因子串关系误匹配 "claude-opus-4-7"（opus-4.7 系列）。
	// 注意：原 map 实现存在 Go map 迭代随机性导致的同类 bug，此处改为有序切片修复。
	families := []modelFamily{
		{name: "opus-5", match: []string{"claude-opus-5"}, pricing: []string{"claude-opus-5", "claude-opus-4-8"}},
		{name: "opus-4.8", match: []string{"claude-opus-4-8", "claude-opus-4.8"}, pricing: []string{"claude-opus-4-8", "claude-opus-4.8", "claude-opus-4-7", "claude-opus-4-6"}},
		{name: "opus-4.7", match: []string{"claude-opus-4-7", "claude-opus-4.7"}, pricing: []string{"claude-opus-4-7", "claude-opus-4.7", "claude-opus-4-6"}},
		{name: "opus-4.6", match: []string{"claude-opus-4-6", "claude-opus-4.6"}},
		{name: "opus-4.5", match: []string{"claude-opus-4-5", "claude-opus-4.5"}},
		{name: "opus-4", match: []string{"claude-opus-4", "claude-3-opus"}},
		{name: "sonnet-4.5", match: []string{"claude-sonnet-4-5", "claude-sonnet-4.5"}},
		{name: "sonnet-4", match: []string{"claude-sonnet-4", "claude-3-5-sonnet"}},
		{name: "sonnet-3.5", match: []string{"claude-3-5-sonnet", "claude-3.5-sonnet"}},
		{name: "sonnet-3", match: []string{"claude-3-sonnet"}},
		{name: "haiku-3.5", match: []string{"claude-3-5-haiku", "claude-3.5-haiku"}},
		{name: "haiku-3", match: []string{"claude-3-haiku"}},
	}

	// Phase 1: 按有序切片归类（最具体的系列优先匹配）
	var matched *modelFamily
	for i := range families {
		for _, pattern := range families[i].match {
			if strings.Contains(model, pattern) || strings.Contains(model, strings.ReplaceAll(pattern, "-", "")) {
				matched = &families[i]
				break
			}
		}
		if matched != nil {
			break
		}
	}

	// Phase 2: 二次兜底——当模型 ID 不含已知模式串时，按关键字粗分
	if matched == nil {
		var fallbackName string
		switch {
		case strings.Contains(model, "opus"):
			switch {
			case strings.Contains(model, "opus-5") || strings.Contains(model, "opus5"):
				fallbackName = "opus-5"
			case strings.Contains(model, "4.8") || strings.Contains(model, "4-8"):
				fallbackName = "opus-4.8"
			case strings.Contains(model, "4.7") || strings.Contains(model, "4-7"):
				fallbackName = "opus-4.7"
			case strings.Contains(model, "4.6") || strings.Contains(model, "4-6"):
				fallbackName = "opus-4.6"
			case strings.Contains(model, "4.5") || strings.Contains(model, "4-5"):
				fallbackName = "opus-4.5"
			default:
				fallbackName = "opus-4"
			}
		case strings.Contains(model, "sonnet"):
			switch {
			case strings.Contains(model, "4.5") || strings.Contains(model, "4-5"):
				fallbackName = "sonnet-4.5"
			case strings.Contains(model, "3-5") || strings.Contains(model, "3.5"):
				fallbackName = "sonnet-3.5"
			default:
				fallbackName = "sonnet-4"
			}
		case strings.Contains(model, "haiku"):
			switch {
			case strings.Contains(model, "3-5") || strings.Contains(model, "3.5"):
				fallbackName = "haiku-3.5"
			default:
				fallbackName = "haiku-3"
			}
		}
		if fallbackName != "" {
			for i := range families {
				if families[i].name == fallbackName {
					matched = &families[i]
					break
				}
			}
		}
	}

	if matched == nil {
		return nil
	}

	// Phase 3: 在定价数据中查找该系列的价格
	lookups := matched.pricing
	if lookups == nil {
		lookups = matched.match
	}
	for _, pattern := range lookups {
		for key, pricing := range s.pricingData {
			keyLower := strings.ToLower(key)
			if matched.name == "opus-5" && claude.IsOpus55(keyLower) {
				continue
			}
			if strings.Contains(keyLower, pattern) {
				logger.LegacyPrintf("service.pricing", "[Pricing] Fuzzy matched %s -> %s", model, key)
				return pricing
			}
		}
	}

	return nil
}

// matchOpenAIModel OpenAI 模型回退匹配策略
// 回退顺序：
// 1. gpt-5.3-codex-spark* -> gpt-5.1-codex（按业务要求固定计费）
// 2. gpt-5.2-codex -> gpt-5.2（去掉后缀如 -codex, -mini, -max 等）
// 3. gpt-5.2-20251222 -> gpt-5.2（去掉日期版本号）
// 4. gpt-5.3-codex -> gpt-5.2-codex
// 5. gpt-5.4* -> 业务静态兜底价
// 6. 最终回退到 DefaultTestModel (gpt-5.1-codex)
func (s *PricingService) matchOpenAIModel(model string) *LiteLLMModelPricing {
	if base := openai.GPT63ModelID(model); base != "" {
		if pricing := s.pricingData[base]; pricing != nil {
			return pricing
		}
		return openAIGPT63AstraFallbackPricing
	}
	if openai.IsGPT61TerraModelSpelling(model) {
		if pricing, ok := s.pricingData["gpt-6.1-terra"]; ok {
			return pricing
		}
		return openAIGPT61TerraFallbackPricing
	}
	if strings.HasPrefix(canonicalizeOpenAIModelAliasSpelling(model), "gpt-6.1-terra-") {
		return nil
	}
	if openai.IsGPT61SolModelSpelling(model) {
		if pricing, ok := s.pricingData["gpt-6.1-sol"]; ok {
			return pricing
		}
		return openAIGPT61SolFallbackPricing
	}
	if openai.IsGPT6SolOrLunaModelSpelling(model) {
		base := "gpt-6-sol"
		fallback := openAIGPT6SolFallbackPricing
		if strings.HasPrefix(lastSegment(model), "gpt-6-luna") {
			base = "gpt-6-luna"
			fallback = openAIGPT6LunaFallbackPricing
		}
		if pricing, ok := s.pricingData[base]; ok {
			return pricing
		}
		return fallback
	}
	if strings.HasPrefix(model, "gpt-5.3-codex-spark") {
		if pricing, ok := s.pricingData["gpt-5.1-codex"]; ok {
			logger.LegacyPrintf("service.pricing", "[Pricing][SparkBilling] %s -> %s billing", model, "gpt-5.1-codex")
			logger.With(zap.String("component", "service.pricing")).
				Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.1-codex"))
			return pricing
		}
	}

	// 尝试的回退变体
	variants := s.generateOpenAIModelVariants(model, openAIModelDatePattern)

	for _, variant := range variants {
		if pricing, ok := s.pricingData[variant]; ok {
			logger.With(zap.String("component", "service.pricing")).
				Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, variant))
			return pricing
		}
	}

	if strings.HasPrefix(model, "gpt-5.3-codex") {
		if pricing, ok := s.pricingData["gpt-5.2-codex"]; ok {
			logger.With(zap.String("component", "service.pricing")).
				Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.2-codex"))
			return pricing
		}
	}

	if isOpenAIGPT6AstraPricingModel(model) {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-6-astra(static)"))
		return openAIGPT6AstraFallbackPricing
	}

	if pricing, staticName := openAIGPT56StaticFallbackPricing(model); pricing != nil {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, staticName))
		return pricing
	}

	// GPT-5.5 回退到 GPT-5.4 定价
	if strings.HasPrefix(model, "gpt-5.5") {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.4(static)"))
		return openAIGPT54FallbackPricing
	}

	if strings.HasPrefix(model, "gpt-5.4-mini") {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.4-mini(static)"))
		return openAIGPT54MiniFallbackPricing
	}

	if strings.HasPrefix(model, "gpt-5.4-nano") {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.4-nano(static)"))
		return openAIGPT54NanoFallbackPricing
	}

	if strings.HasPrefix(model, "gpt-5.4") {
		logger.With(zap.String("component", "service.pricing")).
			Info(fmt.Sprintf("[Pricing] OpenAI fallback matched %s -> %s", model, "gpt-5.4(static)"))
		return openAIGPT54FallbackPricing
	}

	if requiresCodexDirectImages(model) {
		return openAIGPTImage26FallbackPricing
	}
	for _, imageModel := range []string{"gpt-image-2.5-flare", "gpt-image-2.5-sunburst"} {
		if model == imageModel || model == imageModel+"-2026-09-08" {
			return openAIGPTImage25FallbackPricing
		}
	}

	if isOpenAIImageGenerationModel(model) {
		for _, candidate := range []string{"gpt-image-2", "gpt-image-1.5", "gpt-image-1"} {
			if pricing, ok := s.pricingData[candidate]; ok {
				logger.LegacyPrintf("service.pricing", "[Pricing] OpenAI image fallback matched %s -> %s", model, candidate)
				return pricing
			}
		}
		return nil
	}

	// 最终回退到 DefaultTestModel
	defaultModel := strings.ToLower(openai.DefaultTestModel)
	if pricing, ok := s.pricingData[defaultModel]; ok {
		logger.LegacyPrintf("service.pricing", "[Pricing] OpenAI fallback to default model %s -> %s", model, defaultModel)
		return pricing
	}

	return nil
}

func openAIGPT56StaticFallbackPricing(model string) (*LiteLLMModelPricing, string) {
	switch {
	case strings.HasPrefix(model, "gpt-5.6-sol"):
		return openAIGPT56SolFallbackPricing, "gpt-5.6-sol(static)"
	case strings.HasPrefix(model, "gpt-5.6-terra"):
		return openAIGPT56TerraFallbackPricing, "gpt-5.6-terra(static)"
	case strings.HasPrefix(model, "gpt-5.6-luna"):
		return openAIGPT56LunaFallbackPricing, "gpt-5.6-luna(static)"
	default:
		return nil, ""
	}
}

// generateOpenAIModelVariants 生成 OpenAI 模型的回退变体列表
func (s *PricingService) generateOpenAIModelVariants(model string, datePattern *regexp.Regexp) []string {
	seen := make(map[string]bool)
	var variants []string

	addVariant := func(v string) {
		if v != model && !seen[v] {
			seen[v] = true
			variants = append(variants, v)
		}
	}

	// 1. 去掉日期版本号: gpt-5.2-20251222 -> gpt-5.2
	withoutDate := datePattern.ReplaceAllString(model, "")
	if withoutDate != model {
		addVariant(withoutDate)
	}

	// 2. 提取基础版本号: gpt-5.2-codex -> gpt-5.2
	// 只匹配纯数字版本号格式 gpt-X 或 gpt-X.Y，不匹配 gpt-4o 这种带字母后缀的
	if matches := openAIModelBasePattern.FindStringSubmatch(model); len(matches) > 1 {
		addVariant(matches[1])
	}

	// 3. 同时去掉日期后再提取基础版本号
	if withoutDate != model {
		if matches := openAIModelBasePattern.FindStringSubmatch(withoutDate); len(matches) > 1 {
			addVariant(matches[1])
		}
	}

	return variants
}

// GetStatus 获取服务状态
func (s *PricingService) GetStatus() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return map[string]any{
		"model_count":  len(s.pricingData),
		"last_updated": s.lastUpdated,
		"local_hash":   s.localHash[:min(8, len(s.localHash))],
	}
}

// ForceUpdate 强制更新
func (s *PricingService) ForceUpdate() error {
	return s.downloadPricingData(context.Background())
}

// getPricingFilePath 获取价格文件路径
func (s *PricingService) getPricingFilePath() string {
	return filepath.Join(s.cfg.Pricing.DataDir, "model_pricing.json")
}

// getHashFilePath 获取哈希文件路径
func (s *PricingService) getHashFilePath() string {
	return filepath.Join(s.cfg.Pricing.DataDir, "model_pricing.sha256")
}

// isNumeric 检查字符串是否为纯数字
func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

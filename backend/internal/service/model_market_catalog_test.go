//go:build unit

package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type modelMarketSettingRepoStub struct {
	values map[string]string
}

func (s *modelMarketSettingRepoStub) Get(ctx context.Context, key string) (*Setting, error) {
	if value, ok := s.values[key]; ok {
		return &Setting{Key: key, Value: value}, nil
	}
	return nil, ErrSettingNotFound
}

func (s *modelMarketSettingRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	if value, ok := s.values[key]; ok {
		return value, nil
	}
	return "", ErrSettingNotFound
}

func (s *modelMarketSettingRepoStub) Set(ctx context.Context, key, value string) error {
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[key] = value
	return nil
}

func (s *modelMarketSettingRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := s.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (s *modelMarketSettingRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	for key, value := range settings {
		_ = s.Set(ctx, key, value)
	}
	return nil
}

func (s *modelMarketSettingRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	return s.values, nil
}

func (s *modelMarketSettingRepoStub) Delete(ctx context.Context, key string) error {
	delete(s.values, key)
	return nil
}

type modelMarketGroupRepoStub struct {
	groups map[int64]*Group
}

func (s *modelMarketGroupRepoStub) GetByID(ctx context.Context, id int64) (*Group, error) {
	return s.GetByIDLite(ctx, id)
}

func (s *modelMarketGroupRepoStub) GetByIDLite(ctx context.Context, id int64) (*Group, error) {
	if group, ok := s.groups[id]; ok {
		return group, nil
	}
	return nil, ErrGroupNotFound
}

func (s *modelMarketGroupRepoStub) Create(ctx context.Context, group *Group) error {
	panic("unexpected Create call")
}

func (s *modelMarketGroupRepoStub) Update(ctx context.Context, group *Group) error {
	panic("unexpected Update call")
}

func (s *modelMarketGroupRepoStub) Delete(ctx context.Context, id int64) error {
	panic("unexpected Delete call")
}

func (s *modelMarketGroupRepoStub) DeleteCascade(ctx context.Context, id int64) ([]int64, error) {
	panic("unexpected DeleteCascade call")
}

func (s *modelMarketGroupRepoStub) List(ctx context.Context, params pagination.PaginationParams) ([]Group, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (s *modelMarketGroupRepoStub) ListWithFilters(ctx context.Context, params pagination.PaginationParams, platform, status, search string, isExclusive *bool) ([]Group, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (s *modelMarketGroupRepoStub) ListActive(ctx context.Context) ([]Group, error) {
	panic("unexpected ListActive call")
}

func (s *modelMarketGroupRepoStub) ListActiveByPlatform(ctx context.Context, platform string) ([]Group, error) {
	panic("unexpected ListActiveByPlatform call")
}

func (s *modelMarketGroupRepoStub) ExistsByName(ctx context.Context, name string) (bool, error) {
	panic("unexpected ExistsByName call")
}

func (s *modelMarketGroupRepoStub) GetAccountCount(ctx context.Context, groupID int64) (total int64, active int64, err error) {
	panic("unexpected GetAccountCount call")
}

func (s *modelMarketGroupRepoStub) DeleteAccountGroupsByGroupID(ctx context.Context, groupID int64) (int64, error) {
	panic("unexpected DeleteAccountGroupsByGroupID call")
}

func (s *modelMarketGroupRepoStub) GetAccountIDsByGroupIDs(ctx context.Context, groupIDs []int64) ([]int64, error) {
	panic("unexpected GetAccountIDsByGroupIDs call")
}

func (s *modelMarketGroupRepoStub) BindAccountsToGroup(ctx context.Context, groupID int64, accountIDs []int64) error {
	panic("unexpected BindAccountsToGroup call")
}

func (s *modelMarketGroupRepoStub) UpdateSortOrders(ctx context.Context, updates []GroupSortOrderUpdate) error {
	panic("unexpected UpdateSortOrders call")
}

func TestSettingService_GetModelMarketCatalog_FallsBackToDefault(t *testing.T) {
	svc := NewSettingService(&modelMarketSettingRepoStub{}, &config.Config{})

	catalog, err := svc.GetModelMarketCatalog(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, catalog.Groups)
	require.Equal(t, "ChatGPT", catalog.Groups[0].Title)
	require.Equal(t, 1.0, catalog.Groups[0].PriceMultiplier)
	require.Equal(t, "gpt-image-2", catalog.Groups[3].Title)
	require.Equal(t, 1.0, catalog.Groups[3].PriceMultiplier)
	require.Len(t, catalog.Groups[3].Rows, 3)
	require.True(t, catalog.Groups[3].HideOfficialPrice)
	require.True(t, catalog.Groups[3].HideSaving)
	require.Equal(t, "¥0.04", requireModelMarketRow(t, catalog.Groups[3].Rows, "1k").OurPrice)
	require.Equal(t, "¥0.06", requireModelMarketRow(t, catalog.Groups[3].Rows, "2k").OurPrice)
	require.Equal(t, "¥0.1", requireModelMarketRow(t, catalog.Groups[3].Rows, "4k").OurPrice)
	require.Contains(t, catalog.Groups[4].Title, "gpt-image-2-official")
	require.Len(t, catalog.Groups[4].Rows, len(apimartGPTImage2OfficialPriceRows)+1)
	row := requireModelMarketRow(t, catalog.Groups[4].Rows, "1024x1024:auto")
	require.Equal(t, "1024x1024 · 自动", row.Spec)
	require.True(t, catalog.Groups[4].HideOfficialPrice)
	require.True(t, catalog.Groups[4].HideSaving)
	require.Empty(t, row.OfficialPrice)
	require.Empty(t, row.Saving)
	require.Equal(t, "¥0.0061", row.OurPrice)
	require.True(t, catalog.Groups[5].HideOfficialPrice)
	require.True(t, catalog.Groups[5].HideSaving)
	require.Empty(t, catalog.Groups[5].Rows[0].OfficialPrice)
	require.Empty(t, catalog.Groups[5].Rows[0].Saving)
	klingOmni := requireModelMarketGroup(t, catalog.Groups, "kling-v3-omni")
	require.Len(t, klingOmni.Rows, 8)
	require.Equal(t, "¥0.084/秒", requireModelMarketRow(t, klingOmni.Rows, "default").OurPrice)
	require.Equal(t, "¥0.5357/秒", requireModelMarketRow(t, klingOmni.Rows, "4k-sound").OurPrice)
	kling26 := requireModelMarketGroup(t, catalog.Groups, "kling-v2-6")
	require.Len(t, kling26.Rows, 4)
	require.Equal(t, "¥0.1875/秒", requireModelMarketRow(t, kling26.Rows, "pro-sound-voice").OurPrice)
	wan27 := requireModelMarketGroup(t, catalog.Groups, "wan2-7")
	require.Equal(t, "¥0.083/秒", requireModelMarketRow(t, wan27.Rows, "default").OurPrice)
	require.Equal(t, "¥0.137/秒", requireModelMarketRow(t, wan27.Rows, "1080p").OurPrice)
	veoFast := requireModelMarketGroup(t, catalog.Groups, "veo3-1-fast")
	require.Len(t, veoFast.Rows, 4)
	require.Equal(t, "¥0.175/次", requireModelMarketRow(t, veoFast.Rows, "default").OurPrice)
	require.Equal(t, "¥0.8/次", requireModelMarketRow(t, veoFast.Rows, "extend-4k").OurPrice)
	doubaoImage := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-image")
	require.Equal(t, ModelMarketCategoryImage, doubaoImage.Category)
	require.True(t, doubaoImage.HideOfficialPrice)
	require.True(t, doubaoImage.HideSaving)
	require.Len(t, doubaoImage.Rows, 2)
	require.Equal(t, "¥0.028", requireModelMarketRow(t, doubaoImage.Rows, "doubao-seedance-4-0-default").OurPrice)
	require.Equal(t, "¥0.035", requireModelMarketRow(t, doubaoImage.Rows, "doubao-seedance-4-5-default").OurPrice)
	doubaoVideo := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-video")
	require.Equal(t, ModelMarketCategoryVideo, doubaoVideo.Category)
	require.Equal(t, 1.0, doubaoVideo.PriceMultiplier)
	require.False(t, doubaoVideo.HideOfficialPrice)
	require.False(t, doubaoVideo.HideSaving)
	require.Len(t, doubaoVideo.Rows, 12)
	require.Equal(t, "doubao-seedance-2-0-fast-480p-input", doubaoVideo.Rows[0].ID)
	require.Equal(t, "doubao-seedance-2-0-4k", doubaoVideo.Rows[len(doubaoVideo.Rows)-1].ID)
	require.Equal(t, "¥9.108/M token", requireModelMarketRow(t, doubaoVideo.Rows, "doubao-seedance-2-0-fast-480p-input").OurPrice)
	mini := requireModelMarketGroup(t, catalog.Groups, "group-1783505248249")
	require.True(t, mini.Enabled)
	for _, row := range mini.Rows {
		require.True(t, row.Enabled, row.ID)
	}
	for _, group := range []ModelMarketGroup{doubaoVideo, requireModelMarketGroup(t, catalog.Groups, "seedance-2-5")} {
		require.True(t, group.Enabled)
		for _, row := range group.Rows {
			legacy := strings.Contains(row.Spec, "seedance-1.0-") || strings.Contains(row.Spec, "seedance-1.5-")
			require.Equal(t, !legacy, row.Enabled, row.ID)
		}
	}
}

func TestSettingService_SetModelMarketCatalog_PersistsNormalizedCatalog(t *testing.T) {
	repo := &modelMarketSettingRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	saved, err := svc.SetModelMarketCatalog(context.Background(), &ModelMarketCatalog{
		Groups: []ModelMarketGroup{
			{
				ID:              " ChatGPT ",
				Title:           "ChatGPT",
				Category:        "llm",
				PriceMultiplier: 1.25,
				Rows: []ModelMarketPriceRow{
					{Model: "gpt-test", OurPrice: "¥1/M"},
				},
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, ModelMarketCategoryChat, saved.Groups[0].Category)
	require.Equal(t, 1.25, saved.Groups[0].PriceMultiplier)
	require.Equal(t, "gpt-test", saved.Groups[0].Rows[0].ID)

	var raw ModelMarketCatalog
	require.NoError(t, json.Unmarshal([]byte(repo.values[SettingKeyModelMarketCatalog]), &raw))
	require.Equal(t, "chatgpt", raw.Groups[0].ID)
	require.Equal(t, 1.25, raw.Groups[0].PriceMultiplier)
}

func TestNormalizeModelMarketCatalog_DefaultsPriceMultiplier(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Groups: []ModelMarketGroup{
			{
				ID:       "chatgpt",
				Title:    "ChatGPT",
				Category: ModelMarketCategoryChat,
				Rows: []ModelMarketPriceRow{
					{ID: "gpt-test", Model: "gpt-test", OurPrice: "¥1/M", Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, 1.0, catalog.Groups[0].PriceMultiplier)
}

func TestNormalizeModelMarketCatalog_RejectsNegativePriceMultiplier(t *testing.T) {
	_, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Groups: []ModelMarketGroup{
			{
				ID:              "chatgpt",
				Title:           "ChatGPT",
				Category:        ModelMarketCategoryChat,
				PriceMultiplier: -1,
				Rows: []ModelMarketPriceRow{
					{ID: "gpt-test", Model: "gpt-test", OurPrice: "¥1/M", Enabled: true},
				},
			},
		},
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "price multiplier")
}

func TestSettingService_GetModelMarketCatalog_HydratesSupportedGroups(t *testing.T) {
	repo := &modelMarketSettingRepoStub{}
	svc := NewSettingService(repo, &config.Config{})
	svc.SetModelMarketGroupReader(&modelMarketGroupRepoStub{
		groups: map[int64]*Group{
			10: {
				ID:             10,
				Name:           "基础图像",
				Platform:       PlatformOpenAI,
				RateMultiplier: 0.8,
				Status:         StatusActive,
			},
			20: {
				ID:                   20,
				Name:                 "图片低倍率",
				Platform:             PlatformOpenAI,
				RateMultiplier:       1.2,
				ImageRateIndependent: true,
				ImageRateMultiplier:  0.35,
				Status:               StatusActive,
			},
			30: {
				ID:             30,
				Name:           "停用分组",
				Platform:       PlatformOpenAI,
				RateMultiplier: 0.1,
				Status:         "inactive",
			},
		},
	})

	_, err := svc.SetModelMarketCatalog(context.Background(), &ModelMarketCatalog{
		Groups: []ModelMarketGroup{
			{
				ID:                "gpt-image-2",
				Title:             "gpt-image-2",
				Category:          ModelMarketCategoryImage,
				SupportedGroupIDs: []int64{20, 10, 20, 0, -1, 30, 404},
				Rows: []ModelMarketPriceRow{
					{ID: "1k", Spec: "1K", OurPrice: "$0.04", SortOrder: 100, Enabled: true},
				},
				Enabled: true,
			},
		},
	})
	require.NoError(t, err)

	catalog, err := svc.GetModelMarketCatalog(context.Background())
	require.NoError(t, err)
	group := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2")
	require.Equal(t, []int64{20, 10, 30, 404}, group.SupportedGroupIDs)
	require.Len(t, group.SupportedGroups, 2)
	require.Equal(t, int64(20), group.SupportedGroups[0].ID)
	require.Equal(t, "图片低倍率", group.SupportedGroups[0].Name)
	require.Equal(t, 0.35, group.SupportedGroups[0].EffectiveRateMultiplier)
	require.Equal(t, int64(10), group.SupportedGroups[1].ID)
	require.Equal(t, 0.8, group.SupportedGroups[1].EffectiveRateMultiplier)

	var raw ModelMarketCatalog
	require.NoError(t, json.Unmarshal([]byte(repo.values[SettingKeyModelMarketCatalog]), &raw))
	rawGroup := requireModelMarketGroup(t, raw.Groups, "gpt-image-2")
	require.Empty(t, rawGroup.SupportedGroups)
	require.Equal(t, []int64{20, 10, 30, 404}, rawGroup.SupportedGroupIDs)
}

func TestNormalizeModelMarketCatalog_RejectsInvalidRows(t *testing.T) {
	_, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Groups: []ModelMarketGroup{
			{
				ID:       "image",
				Title:    "Image",
				Category: ModelMarketCategoryImage,
				Rows: []ModelMarketPriceRow{
					{ID: "missing-price", Spec: "1024x1024"},
				},
			},
		},
	})
	require.Error(t, err)
}

func TestNormalizeModelMarketCatalog_MigratesTruncatedGPTImage2OfficialRows(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 1,
		Groups: []ModelMarketGroup{
			{
				ID:        "gpt-image-2-official",
				Title:     "gpt-image-2-official",
				Category:  ModelMarketCategoryImage,
				Enabled:   true,
				SortOrder: 100,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "$0.16872", OfficialPrice: "$0.2109", Saving: "20% ↓", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	require.Len(t, catalog.Groups[0].Rows, len(apimartGPTImage2OfficialPriceRows)+1)
	row := requireModelMarketRow(t, catalog.Groups[0].Rows, "2576x3216:medium")
	require.Equal(t, "2576x3216 · 中", row.Spec)
	require.Equal(t, "¥0.1408", row.OurPrice)
	require.Empty(t, row.OfficialPrice)
	require.Empty(t, row.Saving)
	require.True(t, catalog.Groups[0].HideOfficialPrice)
	require.True(t, catalog.Groups[0].HideSaving)
	gptImage2 := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2")
	require.Equal(t, "gpt-image-2", gptImage2.Title)
	require.True(t, gptImage2.HideOfficialPrice)
	require.True(t, gptImage2.HideSaving)
	require.Equal(t, "¥0.04", requireModelMarketRow(t, gptImage2.Rows, "1k").OurPrice)
	require.Equal(t, "¥0.06", requireModelMarketRow(t, gptImage2.Rows, "2k").OurPrice)
	require.Equal(t, "¥0.1", requireModelMarketRow(t, gptImage2.Rows, "4k").OurPrice)
}

func TestNormalizeModelMarketCatalog_MigratesVersion2WithGPTImage2Rows(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 2,
		Groups: []ModelMarketGroup{
			{
				ID:        "chatgpt",
				Title:     "ChatGPT",
				Category:  ModelMarketCategoryChat,
				Enabled:   true,
				SortOrder: 100,
				Rows: []ModelMarketPriceRow{
					{ID: "gpt-test", Model: "gpt-test", OurPrice: "¥1/M", SortOrder: 100, Enabled: true},
				},
			},
			{
				ID:        "gpt-image-2-official",
				Title:     "gpt-image-2-official",
				Category:  ModelMarketCategoryImage,
				Enabled:   true,
				SortOrder: 400,
				Rows:      gptImage2OfficialModelMarketRows(),
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	gptImage2 := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2")
	require.True(t, gptImage2.HideOfficialPrice)
	require.True(t, gptImage2.HideSaving)
	require.Equal(t, "¥0.04", requireModelMarketRow(t, gptImage2.Rows, "1k").OurPrice)
	require.Equal(t, "¥0.06", requireModelMarketRow(t, gptImage2.Rows, "2k").OurPrice)
	require.Equal(t, "¥0.1", requireModelMarketRow(t, gptImage2.Rows, "4k").OurPrice)
	official := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2-official")
	require.Len(t, official.Rows, len(apimartGPTImage2OfficialPriceRows)+1)
	require.True(t, official.HideOfficialPrice)
	require.True(t, official.HideSaving)
	defaultRow := requireModelMarketRow(t, official.Rows, "default")
	require.Equal(t, "¥0.2109", defaultRow.OurPrice)
	require.Empty(t, defaultRow.OfficialPrice)
	require.Empty(t, defaultRow.Saving)
}

func TestNormalizeModelMarketCatalog_MigratesVersion3HiddenColumns(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 3,
		Groups: []ModelMarketGroup{
			{
				ID:        "gpt-image-2-official",
				Title:     "gpt-image-2-official",
				Category:  ModelMarketCategoryImage,
				Enabled:   true,
				SortOrder: 400,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "$0.16872", OfficialPrice: "$0.2109", Saving: "20% ↓", SortOrder: 100, Enabled: true},
				},
			},
			{
				ID:        "kling-v3-omni",
				Title:     "kling-v3-omni",
				Category:  ModelMarketCategoryVideo,
				Enabled:   true,
				SortOrder: 500,
				Rows: []ModelMarketPriceRow{
					{ID: "720p", Spec: "720P 无音频", OurPrice: "$0.0672/秒", OfficialPrice: "6 Credit/秒", Saving: "可配置", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	official := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2-official")
	require.True(t, official.HideOfficialPrice)
	require.True(t, official.HideSaving)
	officialRow := requireModelMarketRow(t, official.Rows, "default")
	require.Equal(t, "¥0.2109", officialRow.OurPrice)
	require.Empty(t, officialRow.OfficialPrice)
	require.Empty(t, officialRow.Saving)
	video := requireModelMarketGroup(t, catalog.Groups, "kling-v3-omni")
	require.True(t, video.HideOfficialPrice)
	require.True(t, video.HideSaving)
	require.Len(t, video.Rows, 8)
	videoRow := requireModelMarketRow(t, video.Rows, "default")
	require.Equal(t, "¥0.084/秒", videoRow.OurPrice)
	require.Empty(t, videoRow.OfficialPrice)
	require.Empty(t, videoRow.Saving)
}

func TestNormalizeModelMarketCatalog_MigratesVersion4GPTImage2HiddenColumns(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 4,
		Groups: []ModelMarketGroup{
			{
				ID:        "gpt-image-2",
				Title:     "gpt-image-2",
				Category:  ModelMarketCategoryImage,
				Enabled:   true,
				SortOrder: 390,
				Rows: []ModelMarketPriceRow{
					{ID: "1k", Spec: "1K", OurPrice: "$0.04", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	gptImage2 := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2")
	require.True(t, gptImage2.HideOfficialPrice)
	require.True(t, gptImage2.HideSaving)
}

func TestNormalizeModelMarketCatalog_MigratesVersion6DoubaoSeedanceGroups(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 6,
		Groups: []ModelMarketGroup{
			{
				ID:        "chatgpt",
				Title:     "ChatGPT",
				Category:  ModelMarketCategoryChat,
				Enabled:   true,
				SortOrder: 100,
				Rows: []ModelMarketPriceRow{
					{ID: "gpt-test", Model: "gpt-test", OurPrice: "¥1/M", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	doubaoImage := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-image")
	require.Equal(t, ModelMarketCategoryImage, doubaoImage.Category)
	require.True(t, doubaoImage.HideOfficialPrice)
	require.True(t, doubaoImage.HideSaving)
	require.Equal(t, "¥0.028", requireModelMarketRow(t, doubaoImage.Rows, "doubao-seedance-4-0-default").OurPrice)
	require.Equal(t, "¥0.035", requireModelMarketRow(t, doubaoImage.Rows, "doubao-seedance-4-5-default").OurPrice)
	doubaoVideo := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-video")
	require.Equal(t, ModelMarketCategoryVideo, doubaoVideo.Category)
	require.False(t, doubaoVideo.HideOfficialPrice)
	require.False(t, doubaoVideo.HideSaving)
	require.Len(t, doubaoVideo.Rows, 12)
	require.Equal(t, "doubao-seedance-2-0-fast-480p-input", doubaoVideo.Rows[0].ID)
	require.Equal(t, "doubao-seedance-2-0-4k", doubaoVideo.Rows[len(doubaoVideo.Rows)-1].ID)
	for _, row := range doubaoVideo.Rows {
		require.True(t, strings.HasSuffix(row.OurPrice, "/M token"), row.ID)
	}
}

func TestNormalizeModelMarketCatalog_MigratesVersion7OfficialVideoPrices(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 7,
		Groups: []ModelMarketGroup{
			{
				ID:        "kling-v3-omni",
				Title:     "kling-v3-omni",
				Category:  ModelMarketCategoryVideo,
				Enabled:   true,
				SortOrder: 500,
				Rows: []ModelMarketPriceRow{
					{ID: "720p", Spec: "720P 无音频", OurPrice: "$0.0672/秒", SortOrder: 100, Enabled: true},
				},
			},
			{
				ID:        "kling-v2-6",
				Title:     "kling-v2-6",
				Category:  ModelMarketCategoryVideo,
				Enabled:   true,
				SortOrder: 600,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "$0.0368/秒", SortOrder: 100, Enabled: true},
				},
			},
			{
				ID:        "wan2-7",
				Title:     "wan2.7",
				Category:  ModelMarketCategoryVideo,
				Enabled:   true,
				SortOrder: 700,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "$0.0664/秒", SortOrder: 100, Enabled: true},
				},
			},
			{
				ID:        "veo3-1-fast",
				Title:     "veo3.1-fast",
				Category:  ModelMarketCategoryVideo,
				Enabled:   true,
				SortOrder: 800,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "$0.18/秒", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	klingOmni := requireModelMarketGroup(t, catalog.Groups, "kling-v3-omni")
	require.Len(t, klingOmni.Rows, 8)
	require.Equal(t, "¥0.084/秒", requireModelMarketRow(t, klingOmni.Rows, "default").OurPrice)
	require.Equal(t, "¥0.5357/秒", requireModelMarketRow(t, klingOmni.Rows, "4k").OurPrice)
	require.True(t, klingOmni.HideOfficialPrice)
	require.True(t, klingOmni.HideSaving)
	kling26 := requireModelMarketGroup(t, catalog.Groups, "kling-v2-6")
	require.Len(t, kling26.Rows, 4)
	require.Equal(t, "¥0.046/秒", requireModelMarketRow(t, kling26.Rows, "default").OurPrice)
	require.Equal(t, "¥0.1875/秒", requireModelMarketRow(t, kling26.Rows, "pro-sound-voice").OurPrice)
	wan27 := requireModelMarketGroup(t, catalog.Groups, "wan2-7")
	require.Equal(t, "¥0.083/秒", requireModelMarketRow(t, wan27.Rows, "default").OurPrice)
	require.Equal(t, "¥0.137/秒", requireModelMarketRow(t, wan27.Rows, "1080p").OurPrice)
	veoFast := requireModelMarketGroup(t, catalog.Groups, "veo3-1-fast")
	require.Len(t, veoFast.Rows, 4)
	require.Equal(t, "¥0.175/次", requireModelMarketRow(t, veoFast.Rows, "default").OurPrice)
	require.Equal(t, "¥0.8/次", requireModelMarketRow(t, veoFast.Rows, "extend-4k").OurPrice)
	doubaoVideo := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-video")
	require.Len(t, doubaoVideo.Rows, 12)
}

func TestNormalizeModelMarketCatalog_MigratesVersion8DoubaoSeedanceVideoOrder(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 8,
		Groups: []ModelMarketGroup{
			{
				ID:                "doubao-seedance-video",
				Title:             "Doubao Seedance 视频",
				Category:          ModelMarketCategoryVideo,
				SupportedGroupIDs: []int64{20, 10},
				Enabled:           true,
				SortOrder:         900,
				Rows: []ModelMarketPriceRow{
					{ID: "doubao-seedance-1-0-pro-fast-480p", Spec: "doubao-seedance-1-0-pro-fast - 480P", OurPrice: "$0.011", SortOrder: 100, Enabled: true},
					{ID: "doubao-seedance-2-0-fast-480p-input", Spec: "doubao-seedance-2.0-fast · 480P-input", OurPrice: "$0.0435", SortOrder: 2100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	doubaoVideo := requireModelMarketGroup(t, catalog.Groups, "doubao-seedance-video")
	require.Equal(t, []int64{20, 10}, doubaoVideo.SupportedGroupIDs)
	require.Len(t, doubaoVideo.Rows, 12)
	require.Equal(t, "doubao-seedance-2-0-fast-480p-input", doubaoVideo.Rows[0].ID)
	require.Equal(t, "doubao-seedance-2.0-fast · 480P-input", doubaoVideo.Rows[0].Spec)
	require.Equal(t, "¥9.108/M token", doubaoVideo.Rows[0].OurPrice)
	require.Equal(t, "doubao-seedance-2-0-480p-input", doubaoVideo.Rows[4].ID)
	require.Equal(t, "doubao-seedance-2-0-4k", doubaoVideo.Rows[len(doubaoVideo.Rows)-1].ID)
}

func TestNormalizeModelMarketCatalog_MigratesVersion10GPTImage2OfficialDisplayPrices(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{
		Version: 10,
		Groups: []ModelMarketGroup{
			{
				ID:                "gpt-image-2-official",
				Title:             "gpt-image-2-official",
				Category:          ModelMarketCategoryImage,
				SupportedGroupIDs: []int64{20, 10},
				PriceMultiplier:   1.3,
				Enabled:           true,
				SortOrder:         400,
				Rows: []ModelMarketPriceRow{
					{ID: "default", Spec: "默认", OurPrice: "¥1.77156", SortOrder: 100, Enabled: true},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, catalog.Version)
	official := requireModelMarketGroup(t, catalog.Groups, "gpt-image-2-official")
	require.Equal(t, []int64{20, 10}, official.SupportedGroupIDs)
	require.Equal(t, 1.3, official.PriceMultiplier)
	require.Len(t, official.Rows, len(apimartGPTImage2OfficialPriceRows)+1)
	require.Equal(t, "¥0.2109", requireModelMarketRow(t, official.Rows, "default").OurPrice)
	require.Equal(t, "¥0.1408", requireModelMarketRow(t, official.Rows, "2576x3216:medium").OurPrice)
	require.True(t, official.HideOfficialPrice)
	require.True(t, official.HideSaving)
}

func TestDefaultModelMarketCatalog_OfficialVideoPricesX7(t *testing.T) {
	catalog := DefaultModelMarketCatalog()
	videoGroups, videoRows := 0, 0
	for _, group := range catalog.Groups {
		if group.Category != ModelMarketCategoryVideo {
			require.Equal(t, 1.0, group.PriceMultiplier, group.ID)
			continue
		}
		if strings.HasSuffix(group.ID, "-special") {
			require.Equal(t, 1.0, group.PriceMultiplier, group.ID)
			for _, row := range group.Rows {
				require.True(t, strings.HasSuffix(row.OurPrice, " 积分/秒"), row.ID)
				require.True(t, strings.HasSuffix(row.OfficialPrice, "积分/秒"), row.ID)
			}
			continue
		}
		videoGroups++
		expectedMultiplier := 7.0
		if group.ID == "doubao-seedance-video" || group.ID == "seedance-2-5" || group.ID == "group-1783505248249" {
			expectedMultiplier = 1
		}
		require.Equal(t, expectedMultiplier, group.PriceMultiplier, group.ID)
		unit := "/秒"
		if group.ID == "veo3-1-fast" {
			unit = "/次"
		}
		for _, row := range group.Rows {
			videoRows++
			rowUnit := unit
			if expectedMultiplier == 1 {
				rowUnit = "/M token"
			}
			require.True(t, strings.HasSuffix(row.OurPrice, rowUnit), "%s/%s: %s", group.ID, row.ID, row.OurPrice)
		}
	}
	require.Equal(t, 7, videoGroups)
	require.Equal(t, 42, videoRows)

	// Seedance uses native token prices; other models retain the APIMart baseline.
	for _, tc := range []struct {
		groupID string
		rowID   string
		base    string
		display float64
	}{
		{"doubao-seedance-video", "doubao-seedance-2-0-fast-720p", "¥15.318/M token", 15.318},
		{"doubao-seedance-video", "doubao-seedance-2-0-1080p", "¥36.363/M token", 36.363},
		{"group-1783505248249", "row-1783505306521", "¥6.877/M token", 6.877},
		{"seedance-2-5", "row-1786974745545", "¥55.7865/M token", 55.7865},
		{"kling-v2-6", "pro", "¥0.078125/秒", 0.546875},
		{"veo3-1-fast", "default", "¥0.175/次", 1.225},
		{"veo3-1-fast", "extend-4k", "¥0.8/次", 5.6},
	} {
		t.Run(tc.groupID+"/"+tc.rowID, func(t *testing.T) {
			group := requireModelMarketGroup(t, catalog.Groups, tc.groupID)
			row := requireModelMarketRow(t, group.Rows, tc.rowID)
			require.Equal(t, tc.base, row.OurPrice)
			base, err := strconv.ParseFloat(strings.Split(strings.TrimPrefix(row.OurPrice, "¥"), "/")[0], 64)
			require.NoError(t, err)
			require.InDelta(t, tc.display, base*group.PriceMultiplier, 1e-10)
		})
	}
}

func TestNormalizeModelMarketCatalog_MigratesOfficialVideoPricesX7PreservingConfiguration(t *testing.T) {
	for version := 11; version < 16; version++ {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			input, err := NormalizeModelMarketCatalog(DefaultModelMarketCatalog())
			require.NoError(t, err)
			// This historical fixture predates the per-second special edition.
			for i := len(input.Groups) - 1; i >= 0; i-- {
				if strings.HasSuffix(input.Groups[i].ID, "-special") {
					input.Groups = append(input.Groups[:i], input.Groups[i+1:]...)
				}
			}
			input.Version = version
			input.UpdatedAt = "2026-10-27"
			for i := range input.Groups {
				group := &input.Groups[i]
				if group.Category != ModelMarketCategoryVideo {
					continue
				}
				// The historical Seedance catalogs predate the two standard 4K rows.
				if group.ID == "doubao-seedance-video" || group.ID == "seedance-2-5" {
					group.Rows = group.Rows[:len(group.Rows)-2]
				}
				group.PriceMultiplier = 7.2
				group.Enabled = false
				group.Description = "保留管理员说明"
				group.SupportedGroupIDs = []int64{20, 10}
				group.SortOrder += 10
				for j := range group.Rows {
					group.Rows[j].OurPrice = "¥99/旧单位"
					group.Rows[j].Enabled = false
					group.Rows[j].Note = "保留规格说明"
				}
			}
			video := &input.Groups[6]
			require.Equal(t, "kling-v3-omni", video.ID)
			video.Rows = append(video.Rows, ModelMarketPriceRow{
				ID: "custom", Spec: "自定义规格", OurPrice: "¥3/次", SortOrder: 9999, Enabled: true,
			})
			// Administrators may use their own IDs for existing model cards and rows.
			mini := &input.Groups[len(input.Groups)-2]
			mini.ID = "custom-mini"
			mini.Rows[3].ID = "custom-720p"

			catalog, err := NormalizeModelMarketCatalog(input)
			require.NoError(t, err)
			require.Equal(t, modelMarketCatalogVersion, catalog.Version)
			require.Equal(t, input.UpdatedAt, catalog.UpdatedAt)
			require.Len(t, catalog.Groups, len(input.Groups)+3)
			require.Len(t, requireModelMarketGroup(t, catalog.Groups, "seedance-2-5-relay-special").Rows, 4)
			require.Len(t, requireModelMarketGroup(t, catalog.Groups, "seedance-2-0-special").Rows, 12)
			special := requireModelMarketGroup(t, catalog.Groups, "seedance-2-5-special")
			require.Len(t, special.Rows, 6)
			for _, row := range special.Rows {
				require.Contains(t, row.OfficialPrice, "积分/秒")
				require.True(t, strings.HasSuffix(row.OurPrice, " 积分/秒"), row.ID)
			}
			expected := DefaultModelMarketCatalog()
			for _, before := range input.Groups {
				got := requireModelMarketGroup(t, catalog.Groups, before.ID)
				if before.Category != ModelMarketCategoryVideo {
					require.Equal(t, before, got)
					continue
				}
				priceGroupID := before.ID
				if before.ID == "custom-mini" {
					priceGroupID = "group-1783505248249"
				}
				prices := requireModelMarketGroup(t, expected.Groups, priceGroupID)
				require.Equal(t, prices.PriceMultiplier, got.PriceMultiplier)
				require.Equal(t, before.Enabled, got.Enabled)
				require.Contains(t, got.Description, before.Description)
				require.Equal(t, before.SupportedGroupIDs, got.SupportedGroupIDs)
				require.Equal(t, before.SortOrder, got.SortOrder)
				added := 0
				if before.ID == "doubao-seedance-video" || before.ID == "seedance-2-5" {
					added = 2
				}
				require.Len(t, got.Rows, len(before.Rows)+added)
				for _, row := range got.Rows {
					if added > 0 && strings.Contains(row.ID, "-4k") {
						require.Equal(t, requireModelMarketRow(t, prices.Rows, row.ID).OurPrice, row.OurPrice)
						continue
					}
					if row.ID == "custom" {
						require.Equal(t, "¥3/次", row.OurPrice)
						continue
					}
					priceID := row.ID
					if row.ID == "custom-720p" {
						priceID = "row-1783505306521"
					}
					require.Equal(t, requireModelMarketRow(t, prices.Rows, priceID).OurPrice, row.OurPrice)
					require.False(t, row.Enabled)
					require.Contains(t, row.Note, "保留规格说明")
				}
			}
			encoded, err := json.Marshal(catalog)
			require.NoError(t, err)
			again, err := ParseModelMarketCatalog(string(encoded))
			require.NoError(t, err)
			require.Equal(t, catalog, again)
		})
	}
}

func TestNormalizeModelMarketCatalog_CurrentVersionPreservesEditedVideoPrices(t *testing.T) {
	catalog, err := NormalizeModelMarketCatalog(DefaultModelMarketCatalog())
	require.NoError(t, err)
	for i := range catalog.Groups {
		if catalog.Groups[i].Category == ModelMarketCategoryVideo {
			catalog.Groups[i].PriceMultiplier = 1.5
			catalog.Groups[i].Rows[0].OurPrice = "¥2/次"
		}
	}
	normalized, err := NormalizeModelMarketCatalog(catalog)
	require.NoError(t, err)
	require.Equal(t, catalog, normalized)
}

func TestNormalizeModelMarketCatalog_SeedanceTokenPricesFromVersion18(t *testing.T) {
	for _, version := range []int{16, 17, 18} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			video := doubaoSeedanceVideoModelMarketGroup()
			video.PriceMultiplier = 7
			video.Description = "管理员说明"
			video.SupportedGroupIDs = []int64{42}
			video.Enabled = false
			video.Rows[0].ID = "custom-fast-id"
			video.Rows[0].Note = "原备注"
			video.Rows = append(video.Rows, ModelMarketPriceRow{ID: "custom", Spec: "1080P 5秒", OurPrice: "¥0.1-0.2/次", Enabled: true})
			seedance25 := doubaoSeedance25ModelMarketGroup()
			seedance25.PriceMultiplier = 7.2
			for i := range seedance25.Rows {
				seedance25.Rows[i].OurPrice = "¥0.385"
			}
			other := klingV26ModelMarketGroup()
			input := &ModelMarketCatalog{Version: version, Groups: []ModelMarketGroup{video, seedance25, other}}
			catalog, err := NormalizeModelMarketCatalog(input)
			require.NoError(t, err)
			require.Equal(t, modelMarketCatalogVersion, catalog.Version)
			got := requireModelMarketGroup(t, catalog.Groups, video.ID)
			require.False(t, got.Enabled)
			require.Equal(t, []int64{42}, got.SupportedGroupIDs)
			require.Contains(t, got.Description, "管理员说明")
			require.Contains(t, got.Description, "标准版和快速版按规格报价")
			require.Equal(t, 1.0, got.PriceMultiplier)
			require.Equal(t, "¥9.108/M token", got.Rows[0].OurPrice)
			require.Contains(t, got.Rows[0].Note, "原备注")
			require.Contains(t, got.Rows[0].Note, "有参考视频")
			require.Len(t, got.Rows, 13) // Twelve Ark specs plus the administrator's custom row.
			require.Equal(t, "¥0.7-1.4/次", requireModelMarketRow(t, got.Rows, "custom").OurPrice)
			require.Equal(t, "1080P 5秒", requireModelMarketRow(t, got.Rows, "custom").Spec)
			got25 := requireModelMarketGroup(t, catalog.Groups, seedance25.ID)
			require.Equal(t, 1.0, got25.PriceMultiplier)
			require.Equal(t, "¥55.7865/M token", got25.Rows[5].OurPrice)
			require.Equal(t, other, requireModelMarketGroup(t, catalog.Groups, other.ID))
			again, err := NormalizeModelMarketCatalog(catalog)
			require.NoError(t, err)
			require.Equal(t, catalog, again)
		})
	}
}

func TestNormalizeModelMarketCatalog_SeedanceCustomGroupIDsAndDisplayPrecision(t *testing.T) {
	video := doubaoSeedanceVideoModelMarketGroup()
	video.ID = "admin-seedance"
	video.PriceMultiplier = 7.23456
	video.Rows = append(video.Rows, ModelMarketPriceRow{ID: "custom", Spec: "自定义规格", OurPrice: "¥0.1/秒", Enabled: true})
	seedance25 := doubaoSeedance25ModelMarketGroup()
	seedance25.ID = "admin-seedance-25"
	catalog, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{Version: 18, Groups: []ModelMarketGroup{video, seedance25}})
	require.NoError(t, err)
	got := requireModelMarketGroup(t, catalog.Groups, video.ID)
	require.Equal(t, 1.0, got.PriceMultiplier)
	require.Equal(t, "¥9.108/M token", got.Rows[0].OurPrice)
	require.Equal(t, "¥0.7235/秒", requireModelMarketRow(t, got.Rows, "custom").OurPrice)
	got25 := requireModelMarketGroup(t, catalog.Groups, seedance25.ID)
	require.Equal(t, "¥55.7865/M token", got25.Rows[5].OurPrice)
}

func TestDefaultModelMarketCatalog_SeedanceOfficialDiscounts(t *testing.T) {
	catalog := DefaultModelMarketCatalog()
	for _, tc := range []struct {
		group, row, price, saving string
	}{
		{"doubao-seedance-video", "doubao-seedance-2-0-fast-480p-input", "9.108", "58.6%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-fast-480p", "15.318", "58.6%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-fast-720p-input", "9.108", "58.6%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-fast-720p", "15.318", "58.6%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-480p-input", "19.964", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-480p", "32.798", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-720p-input", "19.964", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-720p", "32.798", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-1080p-input", "22.103", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-1080p", "36.363", "28.7%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-4k-input", "13.8", "13.75%"},
		{"doubao-seedance-video", "doubao-seedance-2-0-4k", "22.425", "13.75%"},
		{"group-1783505248249", "row-1783505313753", "4.186", "70.1%"},
		{"group-1783505248249", "row-1783505307724", "6.877", "70.1%"},
		{"group-1783505248249", "row-1783505307543", "4.186", "70.1%"},
		{"group-1783505248249", "row-1783505306521", "6.877", "70.1%"},
		{"seedance-2-5", "row-1786974751659", "30.429", "27.55%"},
		{"seedance-2-5", "row-1786974751489", "50.715", "27.55%"},
		{"seedance-2-5", "row-1786974751152", "30.429", "27.55%"},
		{"seedance-2-5", "row-1786974750959", "50.715", "27.55%"},
		{"seedance-2-5", "row-1786974750779", "33.327", "27.55%"},
		{"seedance-2-5", "seedance-2-5-4k", "22.4595", "27.55%"},
		{"seedance-2-5", "seedance-2-5-4k-input", "13.7655", "27.55%"},
		{"seedance-2-5", "row-1786974745545", "55.7865", "27.55%"},
	} {
		group := requireModelMarketGroup(t, catalog.Groups, tc.group)
		row := requireModelMarketRow(t, group.Rows, tc.row)
		require.Equal(t, "¥"+tc.price+"/M token", row.OurPrice, tc.row)
		require.Equal(t, tc.saving, row.Saving, tc.row)
	}
}

func TestSeedance25MarketDiscountMigratesV27OnlyOnce(t *testing.T) {
	want, err := NormalizeModelMarketCatalog(DefaultModelMarketCatalog())
	require.NoError(t, err)
	for i := range want.Groups {
		g := &want.Groups[i]
		if g.ID == "seedance-2-5" {
			g.Rows[0].Enabled = false
			g.Rows = append(g.Rows, ModelMarketPriceRow{ID: "custom", Spec: "720p", OurPrice: "¥99/M token", SortOrder: 9999, Enabled: true})
		}
	}
	want, err = NormalizeModelMarketCatalog(want)
	require.NoError(t, err)
	old, err := NormalizeModelMarketCatalog(want)
	require.NoError(t, err)
	old.Version = 27
	for i := range old.Groups {
		g := &old.Groups[i]
		if g.ID != "seedance-2-5" {
			continue
		}
		g.Description = strings.ReplaceAll(g.Description, "按视频 token 报价", "按官方视频 token 单价九折")
		for j := range g.Rows {
			if g.Rows[j].ID != "custom" {
				require.Equal(t, "27.55%", g.Rows[j].Saving)
				g.Rows[j].OurPrice, g.Rows[j].Saving = "¥99/M token", "10%"
			}
		}
	}
	got, err := NormalizeModelMarketCatalog(old)
	require.NoError(t, err)
	require.Equal(t, want, got)
	again, err := NormalizeModelMarketCatalog(got)
	require.NoError(t, err)
	require.Equal(t, want, again)
}

func TestNormalizeModelMarketCatalog_SeedanceRetailTokenQuotes(t *testing.T) {
	for _, version := range []int{21, 29} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			want, err := NormalizeModelMarketCatalog(DefaultModelMarketCatalog())
			require.NoError(t, err)
			for i := range want.Groups {
				g := &want.Groups[i]
				switch g.ID {
				case "doubao-seedance-video", "group-1783505248249", "seedance-2-5":
					g.Description += "\n管理员说明"
					g.Rows[0].Note, g.Rows[0].Enabled = "保留备注", false
					g.Rows = append(g.Rows, ModelMarketPriceRow{ID: "custom", Spec: "自定义规格", OurPrice: "¥99/M token", SortOrder: 9999, Enabled: true})
					if g.ID == "seedance-2-5" || version == 29 {
						g.Rows[len(g.Rows)-1].Spec = g.Rows[0].Spec
					}
				}
			}
			old, err := NormalizeModelMarketCatalog(want)
			require.NoError(t, err)
			old.Version = version
			for i := range old.Groups {
				g := &old.Groups[i]
				switch g.ID {
				case "doubao-seedance-video":
					previous := "标准版 4K 九折，其他标准规格八五折，Fast 六折，Mini 五折"
					if version == 21 {
						previous = "两版均按官方价八折计费"
					}
					g.Description = strings.ReplaceAll(g.Description, "标准版和快速版按规格报价", previous)
				case "group-1783505248249":
					g.Description = doubaoSeedanceMiniModelMarketGroup().Description + "\n管理员说明"
				case "seedance-2-5":
					g.Description = strings.ReplaceAll(g.Description, "按视频 token 报价", "按官方视频 token 单价八五折")
				default:
					continue
				}
				for j := range g.Rows {
					r := &g.Rows[j]
					if r.ID == "custom" {
						continue
					}
					previous := 0.85
					switch {
					case g.ID == "group-1783505248249":
						previous = 0.5
					case strings.Contains(r.ID, "-fast-"):
						previous = 0.6
					case g.ID == "doubao-seedance-video" && strings.Contains(r.ID, "-4k"):
						previous = 0.9
					}
					r.OurPrice = scaleModelMarketPriceText(r.OfficialPrice, previous)
					r.Saving = "旧折扣"
				}
			}
			got, err := NormalizeModelMarketCatalog(old)
			require.NoError(t, err)
			require.Equal(t, 30, got.Version)
			require.Equal(t, want, got)
			// A later admin price edit must survive normalizing the upgraded catalog.
			for i := range got.Groups {
				if got.Groups[i].ID == "seedance-2-5" {
					got.Groups[i].Rows[0].OurPrice = "¥5/M token"
				}
			}
			again, err := NormalizeModelMarketCatalog(got)
			require.NoError(t, err)
			require.Equal(t, got, again)
		})
	}
}

func TestDefaultModelMarketCatalog_SeedanceSpecialReferencePrices(t *testing.T) {
	catalog := DefaultModelMarketCatalog()
	for id, prices := range map[string][]string{
		"seedance-2-5-special":       {"0.4025", "1.61", "0.69", "2.76", "0.805", "2.99"},
		"seedance-2-5-relay-special": {"0.69", "2.76", "0.805", "2.99"},
		"seedance-2-0-special":       {"0.46", "1.3455", "0.575", "1.38", "0.69", "1.4145", "0.69", "1.4375", "0.23", "0.5175", "0.115", "0.2875"},
	} {
		group := requireModelMarketGroup(t, catalog.Groups, id)
		require.Contains(t, group.Description, "每秒参考价")
		require.Contains(t, group.Description, "不代表最终扣费")
		require.Len(t, group.Rows, len(prices))
		for i, price := range prices {
			require.Equal(t, price+" 积分/秒", group.Rows[i].OurPrice, "%s/%s", id, group.Rows[i].ID)
		}
	}
}

func TestNormalizeModelMarketCatalog_SeedanceSpecialV28Placeholders(t *testing.T) {
	flash := seedance25SpecialMarketGroup()
	flash.Description = "按秒计费 · 支持素材引用 · 不返回官方结果链接"
	flash.Enabled, flash.HideOfficialPrice, flash.HideSaving = false, true, false
	flash.SortOrder, flash.PriceMultiplier = 990, 1.8
	flash.Rows = flash.Rows[:4] // Deleted rows must not reappear.
	flash.Rows[0].OurPrice, flash.Rows[0].Note = "待定", "保留备注"
	flash.Rows[0].Enabled, flash.Rows[0].SortOrder = false, 500
	// Preserve both a custom sale price and a placeholder with a custom reference cost.
	flash.Rows[1].OurPrice = "8 积分/秒"
	flash.Rows[2].OurPrice, flash.Rows[2].OfficialPrice = "待定", "7 积分/秒"
	// Row 3 already has the final price. The custom row copies a known spec and cost.
	custom := flash.Rows[0]
	custom.ID, custom.SortOrder = "custom", 600
	flash.Rows = append(flash.Rows, custom)
	editions := seedanceSpecialEditions()
	relay, v20 := editions[0], editions[1]
	relay.Description, v20.Description = "按秒计费", "自定义说明"
	relay.Rows[0].OurPrice, v20.Rows[0].OurPrice = "待定", "待定"
	other := flash
	other.ID = "admin-special" // Same title and rows, different card.
	old := &ModelMarketCatalog{Version: 28, Groups: []ModelMarketGroup{flash, relay, v20, other}}

	got, err := NormalizeModelMarketCatalog(old)
	require.NoError(t, err)
	require.Equal(t, modelMarketCatalogVersion, got.Version)
	// Construct the expected catalog by applying only the five intended field changes.
	flash.Description = seedance25SpecialMarketGroup().Description
	flash.Rows = append([]ModelMarketPriceRow(nil), flash.Rows...)
	flash.Rows[0].OurPrice = "0.4025 积分/秒"
	relay.Description = seedanceSpecialReferenceDescription
	relay.Rows[0].OurPrice, v20.Rows[0].OurPrice = "0.69 积分/秒", "0.46 积分/秒"
	want, err := NormalizeModelMarketCatalog(&ModelMarketCatalog{Version: 29, Groups: []ModelMarketGroup{flash, relay, v20, other}})
	require.NoError(t, err)
	require.Equal(t, want, got)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	again, err := ParseModelMarketCatalog(string(encoded))
	require.NoError(t, err)
	require.Equal(t, got, again)
}

func TestPublicModelMarketCatalogProjectsLivePolicyWithoutPersistingIt(t *testing.T) {
	ctx := context.Background()
	special := seedance25SpecialMarketGroup()
	special.Rows[0].OurPrice, special.Rows[0].Note = "0.455 积分/秒", "管理员备注"
	special.Rows[1].OurPrice = "4 积分/秒"
	custom := special.Rows[0]
	custom.ID = "custom"
	special.Rows = append(special.Rows, custom)
	official := requireModelMarketGroup(t, DefaultModelMarketCatalog().Groups, "seedance-2-5")
	official.Rows[0].OurPrice = "¥35.7/M token" // v29: 42 × 0.85
	official.Rows[1].OurPrice, official.Rows[1].Saving = "¥5/M token", "自定义"
	raw, err := json.Marshal(ModelMarketCatalog{Version: 29, Groups: []ModelMarketGroup{special, official}})
	require.NoError(t, err)
	repo := &modelMarketSettingRepoStub{values: map[string]string{SettingKeyModelMarketCatalog: string(raw)}}
	svc := NewSettingService(repo, &config.Config{})
	check := func(officialPrice, specialPrice, plain720, plain4K, ref4K string) {
		t.Helper()
		catalog, err := svc.GetPublicModelMarketCatalog(ctx)
		require.NoError(t, err)
		sg := requireModelMarketGroup(t, catalog.Groups, special.ID)
		flash := requireModelMarketRow(t, sg.Rows, "flash-720p")
		require.Equal(t, specialPrice, flash.OurPrice)
		require.Equal(t, "管理员备注", flash.Note)
		require.Equal(t, "4 积分/秒", requireModelMarketRow(t, sg.Rows, "flash-720p-ref").OurPrice)
		require.Equal(t, custom.OurPrice, requireModelMarketRow(t, sg.Rows, custom.ID).OurPrice)
		g := requireModelMarketGroup(t, catalog.Groups, official.ID)
		require.Equal(t, officialPrice, g.Rows[0].OurPrice)
		require.Equal(t, "¥5/M token", g.Rows[1].OurPrice)
		require.Equal(t, "自定义", g.Rows[1].Saving)
		require.Contains(t, g.Description, "不代表已开通")
		require.Contains(t, g.Description, "/v1/sub2api/video/prices")
		require.Equal(t, plain720, requireModelMarketRow(t, g.Rows, "row-1786974750959").OurPrice)
		require.Equal(t, plain4K, requireModelMarketRow(t, g.Rows, "seedance-2-5-4k").OurPrice)
		require.Equal(t, ref4K, requireModelMarketRow(t, g.Rows, "seedance-2-5-4k-input").OurPrice)
	}
	check("¥30.429/M token", "0.4025 积分/秒", "¥50.715/M token", "¥22.4595/M token", "¥13.7655/M token")
	o, s := "1.2", "1.12345678"
	require.NoError(t, svc.UpdateSeedancePricingPolicy(ctx, &o, &s))
	check("¥31.752/M token", "0.393209873 积分/秒", "¥52.92/M token", "¥23.436/M token", "¥14.364/M token")
	require.Equal(t, string(raw), repo.values[SettingKeyModelMarketCatalog])
	admin, err := svc.GetModelMarketCatalog(ctx)
	require.NoError(t, err)
	_, err = svc.SetModelMarketCatalog(ctx, admin)
	require.NoError(t, err)
	check("¥31.752/M token", "0.393209873 积分/秒", "¥52.92/M token", "¥23.436/M token", "¥14.364/M token")
	empty := ""
	require.NoError(t, svc.UpdateSeedancePricingPolicy(ctx, &empty, nil))
	check("¥30.429/M token", "0.393209873 积分/秒", "¥50.715/M token", "¥22.4595/M token", "¥13.7655/M token")
}

func TestSeedanceOfficialMarketAndAccountPreviewAgree(t *testing.T) {
	ctx := context.Background()
	settings := NewSettingService(&modelMarketSettingRepoStub{values: map[string]string{
		seedanceOfficialMultiplierKey: "1.20", seedanceSpecialMultiplierKey: "1.75",
	}}, &config.Config{})
	market, err := settings.GetPublicModelMarketCatalog(ctx)
	require.NoError(t, err)
	group := requireModelMarketGroup(t, market.Groups, "seedance-2-5")
	a := v2CatalogTestAccount()
	const model = "doubao-seedance-2-5-260628"
	for _, tc := range []struct {
		row, resolution, rate, precharge string
		ref                              bool
	}{
		{"row-1786974750959", "720p", "44.1", "1.5", false},
		{"row-1786974751152", "720p", "26.46", "3", true},
	} {
		t.Run(tc.row, func(t *testing.T) {
			child := "sd_2.5_discount_nvid"
			if tc.ref {
				child = "sd_2.5_discount_vid"
			}
			sku := GlobalAIOPCV2SKU{SKU: tc.row, Revision: "local", ModelKey: "sd_2.5_discount_v1", ChildModelKey: child,
				BillingUnit: "TIME_TOKEN_BASED", UnitPrice: tc.precharge, InputTokenPrice: tc.rate, OutputTokenPrice: tc.rate,
				Resolution: tc.resolution, HasReferenceVideo: &tc.ref, Configured: true}
			a.Extra[GlobalAIOPCV2CatalogExtraKey] = NewGlobalAIOPCV2CatalogUpdate(a, []GlobalAIOPCV2SKU{sku})[GlobalAIOPCV2CatalogExtraKey]
			catalog, err := ReadGlobalAIOPCV2Catalog(a, NewGlobalAIOPCV2Multiplier(ctx, settings))
			require.NoError(t, err)
			req := GlobalAIOPCV2OfficialBatchRequest{CatalogRevision: catalog.CatalogRevision,
				Items: []GlobalAIOPCV2OfficialSelection{{SKU: sku.SKU, SKURevision: sku.Revision, MaxCredits: "20"}}}
			multiplier := NewGlobalAIOPCV2OfficialMultiplier(ctx, settings)
			preview, err := PreviewGlobalAIOPCV2Official(a, req, multiplier)
			require.NoError(t, err)
			require.Len(t, preview.Items, 1)
			item := preview.Items[0]
			require.Equal(t, model, item.PublicModel)
			require.Equal(t, "million_total_tokens", item.EstimatedBillingUnit)
			require.Equal(t, requireModelMarketRow(t, group.Rows, tc.row).OurPrice, "¥"+item.EstimatedUnitPrice+"/M token")
			require.Equal(t, tc.precharge, item.ReserveCreditsPerSecond)
			if tc.ref {
				require.EqualValues(t, 6, item.MaxDurationSeconds)
				require.Equal(t, "21.60000000", item.EstimatedMaxCharge)
			} else {
				require.EqualValues(t, 13, item.MaxDurationSeconds)
				require.Equal(t, "23.40000000", item.EstimatedMaxCharge)
			}
			req.PreviewVersion = preview.PreviewVersion
			update, err := NewGlobalAIOPCV2OfficialConfirmUpdate(a, req, multiplier)
			require.NoError(t, err)
			a.Extra[GlobalAIOPCV2OfficialExtraKey] = update[GlobalAIOPCV2OfficialExtraKey]
			info := SeedanceRequestInfo{Model: model, Resolution: tc.resolution, HasReferenceVideo: tc.ref, DurationSeconds: item.MaxDurationSeconds}
			snapshot, err := QuoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier)
			require.NoError(t, err)
			info.DurationSeconds++
			_, tooLong := QuoteGlobalAIOPCV2OfficialSeedance(a, info, multiplier)
			require.ErrorIs(t, tooLong, ErrGlobalAIOPCV2OfficialNoMatchingSKU)
			reserved, err := snapshot.ReserveAmount()
			require.Equal(t, item.EstimatedMaxCharge, reserved)
			require.NoError(t, err)
			charge, err := snapshot.Charge("10")
			require.NoError(t, err)
			require.Equal(t, "12.00000000", charge)
		})
	}
}

func requireModelMarketGroup(t *testing.T, groups []ModelMarketGroup, id string) ModelMarketGroup {
	t.Helper()
	for _, group := range groups {
		if group.ID == id {
			return group
		}
	}
	require.Failf(t, "model market group not found", "id=%s", id)
	return ModelMarketGroup{}
}

func requireModelMarketRow(t *testing.T, rows []ModelMarketPriceRow, id string) ModelMarketPriceRow {
	t.Helper()
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	require.Failf(t, "model market row not found", "id=%s", id)
	return ModelMarketPriceRow{}
}

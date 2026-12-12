//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type settingUpdateRepoStub struct {
	updates map[string]string
	values  map[string]string
}

func (s *settingUpdateRepoStub) Get(ctx context.Context, key string) (*Setting, error) {
	panic("unexpected Get call")
}

func (s *settingUpdateRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	if s.values != nil {
		if value, ok := s.values[key]; ok {
			return value, nil
		}
	}
	return "", ErrSettingNotFound
}

func (s *settingUpdateRepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *settingUpdateRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	panic("unexpected GetMultiple call")
}

func (s *settingUpdateRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	s.updates = make(map[string]string, len(settings))
	for k, v := range settings {
		s.updates[k] = v
	}
	return nil
}

func (s *settingUpdateRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *settingUpdateRepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}

type settingAntigravityUARepoStub struct {
	values map[string]string
}

func (s *settingAntigravityUARepoStub) Get(ctx context.Context, key string) (*Setting, error) {
	panic("unexpected Get call")
}

func (s *settingAntigravityUARepoStub) GetValue(ctx context.Context, key string) (string, error) {
	if value, ok := s.values[key]; ok {
		return value, nil
	}
	return "", ErrSettingNotFound
}

func (s *settingAntigravityUARepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *settingAntigravityUARepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	panic("unexpected GetMultiple call")
}

func (s *settingAntigravityUARepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	panic("unexpected SetMultiple call")
}

func (s *settingAntigravityUARepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *settingAntigravityUARepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}

type defaultSubGroupReaderStub struct {
	byID  map[int64]*Group
	errBy map[int64]error
	calls []int64
}

func (s *defaultSubGroupReaderStub) GetByID(ctx context.Context, id int64) (*Group, error) {
	s.calls = append(s.calls, id)
	if err, ok := s.errBy[id]; ok {
		return nil, err
	}
	if g, ok := s.byID[id]; ok {
		return g, nil
	}
	return nil, ErrGroupNotFound
}

func TestSettingService_UpdateSettings_DefaultSubscriptions_ValidGroup(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	groupReader := &defaultSubGroupReaderStub{
		byID: map[int64]*Group{
			11: {ID: 11, SubscriptionType: SubscriptionTypeSubscription},
		},
	}
	svc := NewSettingService(repo, &config.Config{})
	svc.SetDefaultSubscriptionGroupReader(groupReader)

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		DefaultSubscriptions: []DefaultSubscriptionSetting{
			{GroupID: 11, ValidityDays: 30},
		},
	})
	require.NoError(t, err)
	require.Equal(t, []int64{11}, groupReader.calls)

	raw, ok := repo.updates[SettingKeyDefaultSubscriptions]
	require.True(t, ok)

	var got []DefaultSubscriptionSetting
	require.NoError(t, json.Unmarshal([]byte(raw), &got))
	require.Equal(t, []DefaultSubscriptionSetting{
		{GroupID: 11, ValidityDays: 30},
	}, got)
}

func TestSettingService_UpdateSettings_DefaultSubscriptions_RejectsNonSubscriptionGroup(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	groupReader := &defaultSubGroupReaderStub{
		byID: map[int64]*Group{
			12: {ID: 12, SubscriptionType: SubscriptionTypeStandard},
		},
	}
	svc := NewSettingService(repo, &config.Config{})
	svc.SetDefaultSubscriptionGroupReader(groupReader)

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		DefaultSubscriptions: []DefaultSubscriptionSetting{
			{GroupID: 12, ValidityDays: 7},
		},
	})
	require.Error(t, err)
	require.Equal(t, "DEFAULT_SUBSCRIPTION_GROUP_INVALID", infraerrors.Reason(err))
	require.Nil(t, repo.updates)
}

func TestSettingService_UpdateSettings_DefaultSubscriptions_RejectsNotFoundGroup(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	groupReader := &defaultSubGroupReaderStub{
		errBy: map[int64]error{
			13: ErrGroupNotFound,
		},
	}
	svc := NewSettingService(repo, &config.Config{})
	svc.SetDefaultSubscriptionGroupReader(groupReader)

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		DefaultSubscriptions: []DefaultSubscriptionSetting{
			{GroupID: 13, ValidityDays: 7},
		},
	})
	require.Error(t, err)
	require.Equal(t, "DEFAULT_SUBSCRIPTION_GROUP_INVALID", infraerrors.Reason(err))
	require.Equal(t, "13", infraerrors.FromError(err).Metadata["group_id"])
	require.Nil(t, repo.updates)
}

func TestSettingService_UpdateSettings_DefaultSubscriptions_RejectsDuplicateGroup(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	groupReader := &defaultSubGroupReaderStub{
		byID: map[int64]*Group{
			11: {ID: 11, SubscriptionType: SubscriptionTypeSubscription},
		},
	}
	svc := NewSettingService(repo, &config.Config{})
	svc.SetDefaultSubscriptionGroupReader(groupReader)

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		DefaultSubscriptions: []DefaultSubscriptionSetting{
			{GroupID: 11, ValidityDays: 30},
			{GroupID: 11, ValidityDays: 60},
		},
	})
	require.Error(t, err)
	require.Equal(t, "DEFAULT_SUBSCRIPTION_GROUP_DUPLICATE", infraerrors.Reason(err))
	require.Equal(t, "11", infraerrors.FromError(err).Metadata["group_id"])
	require.Nil(t, repo.updates)
}

func TestSettingService_UpdateSettings_DefaultSubscriptions_RejectsDuplicateGroupWithoutGroupReader(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		DefaultSubscriptions: []DefaultSubscriptionSetting{
			{GroupID: 11, ValidityDays: 30},
			{GroupID: 11, ValidityDays: 60},
		},
	})
	require.Error(t, err)
	require.Equal(t, "DEFAULT_SUBSCRIPTION_GROUP_DUPLICATE", infraerrors.Reason(err))
	require.Equal(t, "11", infraerrors.FromError(err).Metadata["group_id"])
	require.Nil(t, repo.updates)
}

func TestSettingService_UpdateSettings_RegistrationEmailSuffixWhitelist_Normalized(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		RegistrationEmailSuffixWhitelist: []string{"example.com", "@EXAMPLE.com", " @foo.bar ", "*.EDU.CN"},
	})
	require.NoError(t, err)
	require.Equal(t, `["@example.com","@foo.bar","*.edu.cn"]`, repo.updates[SettingKeyRegistrationEmailSuffixWhitelist])
}

func TestSettingService_UpdateSettings_RegistrationEmailSuffixWhitelist_Invalid(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		RegistrationEmailSuffixWhitelist: []string{"@invalid_domain"},
	})
	require.Error(t, err)
	require.Equal(t, "INVALID_REGISTRATION_EMAIL_SUFFIX_WHITELIST", infraerrors.Reason(err))
}

func TestSettingService_UpdateSettings_RegistrationRiskControls(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		RegistrationRiskEnabled:        true,
		RegistrationRiskSuccessPerIP:   4,
		RegistrationRiskWindowHours:    12,
		RegistrationRiskIPUserAgent:    15,
		RegistrationRiskEmailDomain:    -1,
		RegistrationRiskShortWindowSec: 300,
	})
	require.NoError(t, err)

	require.Equal(t, "true", repo.updates[SettingKeyRegistrationRiskEnabled])
	require.Equal(t, "4", repo.updates[SettingKeyRegistrationRiskSuccessPerIP])
	require.Equal(t, "12", repo.updates[SettingKeyRegistrationRiskWindowHours])
	require.Equal(t, "15", repo.updates[SettingKeyRegistrationRiskIPUserAgent])
	require.Equal(t, "-1", repo.updates[SettingKeyRegistrationRiskEmailDomain])
	require.Equal(t, "300", repo.updates[SettingKeyRegistrationRiskShortWindowSec])
}

func TestSettingService_ParseSettings_RegistrationRiskDefaultsFromConfig(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{
		RateLimit: config.RateLimitConfig{
			RegistrationRisk: config.RegistrationRiskLimitConfig{
				Enabled:                      true,
				SuccessfulRegistrationsPerIP: 6,
				WindowHours:                  48,
				IPUserAgentAttempts:          11,
				EmailDomainAttempts:          13,
				ShortWindowSeconds:           180,
			},
		},
	})

	got := svc.parseSettings(map[string]string{})

	require.True(t, got.RegistrationRiskEnabled)
	require.Equal(t, 6, got.RegistrationRiskSuccessPerIP)
	require.Equal(t, 48, got.RegistrationRiskWindowHours)
	require.Equal(t, 11, got.RegistrationRiskIPUserAgent)
	require.Equal(t, 13, got.RegistrationRiskEmailDomain)
	require.Equal(t, 180, got.RegistrationRiskShortWindowSec)
}

func TestParseDefaultSubscriptions_NormalizesValues(t *testing.T) {
	got := parseDefaultSubscriptions(`[{"group_id":11,"validity_days":30},{"group_id":11,"validity_days":60},{"group_id":0,"validity_days":10},{"group_id":12,"validity_days":99999}]`)
	require.Equal(t, []DefaultSubscriptionSetting{
		{GroupID: 11, ValidityDays: 30},
		{GroupID: 11, ValidityDays: 60},
		{GroupID: 12, ValidityDays: MaxValidityDays},
	}, got)
}

func TestSettingService_UpdateSettings_TablePreferences(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		TableDefaultPageSize: 50,
		TablePageSizeOptions: []int{20, 50, 100},
	})
	require.NoError(t, err)
	require.Equal(t, "50", repo.updates[SettingKeyTableDefaultPageSize])
	require.Equal(t, "[20,50,100]", repo.updates[SettingKeyTablePageSizeOptions])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{
		TableDefaultPageSize: 1000,
		TablePageSizeOptions: []int{20, 100},
	})
	require.NoError(t, err)
	require.Equal(t, "1000", repo.updates[SettingKeyTableDefaultPageSize])
	require.Equal(t, "[20,100]", repo.updates[SettingKeyTablePageSizeOptions])
}

func TestSettingService_UpdateSettings_NormalizesHomeHeroSubtitles(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		HomeHeroTitleTop:    " mapleAI ",
		HomeHeroTitleBottom: " 一键接入方案 ",
		HomeHeroSubtitles:   " 即刻体验 mapleAI 模型 \r\n\r\n 添加客服领取试用额度 \n  ",
	})
	require.NoError(t, err)
	require.Equal(t, "mapleAI", repo.updates[SettingKeyHomeHeroTitleTop])
	require.Equal(t, "一键接入方案", repo.updates[SettingKeyHomeHeroTitleBottom])
	require.Equal(t, "即刻体验 mapleAI 模型\n添加客服领取试用额度", repo.updates[SettingKeyHomeHeroSubtitles])
}

func TestSettingService_UpdateSettings_LeaderboardDailyRewardNormalizesAmounts(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		LeaderboardDailyRewardEnabled:            true,
		LeaderboardDailyRewardMinTotalActualCost: -1,
		LeaderboardDailyRewardRank1Amount:        10.5,
		LeaderboardDailyRewardRank2Amount:        -2,
		LeaderboardDailyRewardRank3Amount:        1.25,
		LeaderboardMinAccountAgeDays:             7,
	})
	require.NoError(t, err)
	require.Equal(t, "true", repo.updates[SettingKeyLeaderboardDailyRewardEnabled])
	require.Equal(t, "0.00000000", repo.updates[SettingKeyLeaderboardDailyRewardMinTotalActualCost])
	require.Equal(t, "10.50000000", repo.updates[SettingKeyLeaderboardDailyRewardRank1Amount])
	require.Equal(t, "0.00000000", repo.updates[SettingKeyLeaderboardDailyRewardRank2Amount])
	require.Equal(t, "1.25000000", repo.updates[SettingKeyLeaderboardDailyRewardRank3Amount])
	require.Equal(t, "7", repo.updates[SettingKeyLeaderboardMinAccountAgeDays])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{LeaderboardMinAccountAgeDays: 0})
	require.NoError(t, err)
	require.Equal(t, "0", repo.updates[SettingKeyLeaderboardMinAccountAgeDays])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{LeaderboardMinAccountAgeDays: -1})
	require.NoError(t, err)
	require.Equal(t, "7", repo.updates[SettingKeyLeaderboardMinAccountAgeDays])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{LeaderboardMinAccountAgeDays: 3650})
	require.NoError(t, err)
	require.Equal(t, "3650", repo.updates[SettingKeyLeaderboardMinAccountAgeDays])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{LeaderboardMinAccountAgeDays: 3651})
	require.NoError(t, err)
	require.Equal(t, "7", repo.updates[SettingKeyLeaderboardMinAccountAgeDays])
	require.Equal(t, 7, svc.parseSettings(nil).LeaderboardMinAccountAgeDays)
}

func TestSettingService_WelfareRechargeDrawSwitch(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})
	ctx := context.Background()
	require.False(t, svc.parseSettings(nil).WelfareRechargeDrawEnabled)
	for _, enabled := range []bool{true, false} {
		require.NoError(t, svc.UpdateSettings(ctx, &SystemSettings{
			WelfareEnabled:             true,
			WelfareDailyCheckinEnabled: true,
			WelfareRechargeDrawEnabled: enabled,
		}))
		settings := svc.parseSettings(repo.updates)
		require.Equal(t, enabled, settings.WelfareRechargeDrawEnabled)
		require.True(t, settings.WelfareDailyCheckinEnabled)
	}
}

func TestSettingService_UpdateSettings_WelfareDailyRewardNormalizesToOneDecimal(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		WelfareEnabled:                        true,
		WelfareDailyCheckinEnabled:            true,
		WelfareDailyCheckinRewardMin:          1.25,
		WelfareDailyCheckinRewardMax:          2.74,
		WelfareDailyCheckinMinAccountAgeHours: -3,
		WelfareDailyCheckinMilestoneEnabled:   true,
		WelfareDailyCheckinMilestone7Amount:   7.5,
	})
	require.NoError(t, err)
	require.Equal(t, "true", repo.updates[SettingKeyWelfareEnabled])
	require.Equal(t, "true", repo.updates[SettingKeyWelfareDailyCheckinEnabled])
	require.Equal(t, "1.30000000", repo.updates[SettingKeyWelfareDailyCheckinRewardMin])
	require.Equal(t, "2.70000000", repo.updates[SettingKeyWelfareDailyCheckinRewardMax])
	require.Equal(t, "0", repo.updates[SettingKeyWelfareDailyCheckinMinAccountAgeHours])
	require.Equal(t, "true", repo.updates[SettingKeyWelfareDailyCheckinMilestoneEnabled])
	require.Equal(t, "7.50000000", repo.updates[SettingKeyWelfareDailyCheckinMilestone7Amount])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{
		WelfareDailyCheckinMinAccountAgeHours: 6,
	})
	require.NoError(t, err)
	require.Equal(t, "6", repo.updates[SettingKeyWelfareDailyCheckinMinAccountAgeHours])
}

func TestSettingService_UpdateSettings_WelfareNewUserTrialSuccessRewardNormalizes(t *testing.T) {
	existingEnabledAt := "2026-05-12T00:00:00Z"
	repo := &settingUpdateRepoStub{values: map[string]string{
		SettingKeyWelfareNewUserTrialSuccessRewardEnabledAt: existingEnabledAt,
	}}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		WelfareEnabled:                         true,
		WelfareNewUserTrialEnabled:             true,
		WelfareNewUserTrialQuotaAmount:         0.1,
		WelfareNewUserTrialSuccessRewardAmount: -2,
	})
	require.NoError(t, err)
	require.Equal(t, "true", repo.updates[SettingKeyWelfareNewUserTrialEnabled])
	require.Equal(t, "0.10000000", repo.updates[SettingKeyWelfareNewUserTrialQuotaAmount])
	require.Equal(t, "0.00000000", repo.updates[SettingKeyWelfareNewUserTrialSuccessRewardAmount])
	require.Equal(t, "", repo.updates[SettingKeyWelfareNewUserTrialSuccessRewardEnabledAt])

	err = svc.UpdateSettings(context.Background(), &SystemSettings{
		WelfareEnabled:                         true,
		WelfareNewUserTrialEnabled:             true,
		WelfareNewUserTrialQuotaAmount:         0.1,
		WelfareNewUserTrialSuccessRewardAmount: 3.25,
	})
	require.NoError(t, err)
	require.Equal(t, "3.25000000", repo.updates[SettingKeyWelfareNewUserTrialSuccessRewardAmount])
	require.Equal(t, existingEnabledAt, repo.updates[SettingKeyWelfareNewUserTrialSuccessRewardEnabledAt])
}

func TestSettingService_UpdateSettings_WelfareNewUserTrialSuccessRewardSetsEnabledAtOnFirstEnable(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		WelfareEnabled:                         true,
		WelfareNewUserTrialEnabled:             true,
		WelfareNewUserTrialQuotaAmount:         0.1,
		WelfareNewUserTrialSuccessRewardAmount: 1,
	})
	require.NoError(t, err)

	enabledAt := repo.updates[SettingKeyWelfareNewUserTrialSuccessRewardEnabledAt]
	require.NotEmpty(t, enabledAt)
	_, err = time.Parse(time.RFC3339, enabledAt)
	require.NoError(t, err)
}

func TestSettingService_UpdateSettings_PaymentVisibleMethodsAndAdvancedScheduler(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		PaymentVisibleMethodAlipaySource:  "alipay",
		PaymentVisibleMethodWxpaySource:   "easypay",
		PaymentVisibleMethodAlipayEnabled: true,
		PaymentVisibleMethodWxpayEnabled:  false,
		OpenAIAdvancedSchedulerEnabled:    true,
	})
	require.NoError(t, err)
	require.Equal(t, VisibleMethodSourceOfficialAlipay, repo.updates[SettingPaymentVisibleMethodAlipaySource])
	require.Equal(t, VisibleMethodSourceEasyPayWechat, repo.updates[SettingPaymentVisibleMethodWxpaySource])
	require.Equal(t, "true", repo.updates[SettingPaymentVisibleMethodAlipayEnabled])
	require.Equal(t, "false", repo.updates[SettingPaymentVisibleMethodWxpayEnabled])
	require.Equal(t, "true", repo.updates[openAIAdvancedSchedulerSettingKey])
}

func TestSettingService_UpdateSettings_AntigravityUserAgentVersion(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		AntigravityUserAgentVersion: "1.23.2",
	})
	require.NoError(t, err)
	require.Equal(t, "1.23.2", repo.updates[SettingKeyAntigravityUserAgentVersion])
}

func TestSettingService_GetAntigravityUserAgentVersion_Precedence(t *testing.T) {
	t.Run("后台设置优先", func(t *testing.T) {
		svc := NewSettingService(&settingAntigravityUARepoStub{values: map[string]string{
			SettingKeyAntigravityUserAgentVersion: "1.24.0",
		}}, &config.Config{})

		require.Equal(t, "1.24.0", svc.GetAntigravityUserAgentVersion(context.Background()))
	})

	t.Run("空值回退配置默认值", func(t *testing.T) {
		svc := NewSettingService(&settingAntigravityUARepoStub{values: map[string]string{
			SettingKeyAntigravityUserAgentVersion: "",
		}}, &config.Config{})

		require.Equal(t, antigravity.GetDefaultUserAgentVersion(), svc.GetAntigravityUserAgentVersion(context.Background()))
	})

	t.Run("缺失回退配置默认值", func(t *testing.T) {
		svc := NewSettingService(&settingAntigravityUARepoStub{values: map[string]string{}}, &config.Config{})

		require.Equal(t, antigravity.GetDefaultUserAgentVersion(), svc.GetAntigravityUserAgentVersion(context.Background()))
	})
}

func TestSettingService_UpdateSettings_RejectsInvalidPaymentVisibleMethodSource(t *testing.T) {
	repo := &settingUpdateRepoStub{}
	svc := NewSettingService(repo, &config.Config{})

	err := svc.UpdateSettings(context.Background(), &SystemSettings{
		PaymentVisibleMethodAlipaySource: "not-a-provider",
	})
	require.Error(t, err)
	require.Equal(t, "INVALID_PAYMENT_VISIBLE_METHOD_SOURCE", infraerrors.Reason(err))
	require.Nil(t, repo.updates)
}

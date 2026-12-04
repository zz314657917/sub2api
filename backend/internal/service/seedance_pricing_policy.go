package service

import (
	"context"
	"errors"
	"fmt"
)

const (
	DefaultSeedanceMultiplier     = "1.15"
	seedanceOfficialMultiplierKey = "globalaiopc_v2_seedance_official_multiplier"
	seedanceSpecialMultiplierKey  = "globalaiopc_v2_seedance_special_multiplier"
)

var ErrInvalidSeedanceMultiplier = errors.New("expected a positive decimal string with up to 12 integer and 8 fractional digits")

// Empty overrides inherit the default independently. Neither value is public settings data.
type SeedancePricingPolicy struct {
	OfficialMultiplier string `json:"official_multiplier"`
	SpecialMultiplier  string `json:"special_multiplier"`
}

func (p SeedancePricingPolicy) EffectiveOfficial() string {
	if p.OfficialMultiplier == "" {
		return DefaultSeedanceMultiplier
	}
	return p.OfficialMultiplier
}

func (p SeedancePricingPolicy) EffectiveSpecial() string {
	if p.SpecialMultiplier == "" {
		return DefaultSeedanceMultiplier
	}
	return p.SpecialMultiplier
}

func validateSeedanceOverride(value string) error {
	if value == "" {
		return nil
	}
	if _, err := v2Decimal(value, false); err != nil {
		return ErrInvalidSeedanceMultiplier
	}
	return nil
}

func (s *SettingService) GetSeedancePricingPolicy(ctx context.Context) (SeedancePricingPolicy, error) {
	if s == nil || s.settingRepo == nil {
		return SeedancePricingPolicy{}, errors.New("pricing settings repository unavailable")
	}
	values, err := s.settingRepo.GetMultiple(ctx, []string{seedanceOfficialMultiplierKey, seedanceSpecialMultiplierKey})
	if err != nil {
		return SeedancePricingPolicy{}, err
	}
	p := SeedancePricingPolicy{OfficialMultiplier: values[seedanceOfficialMultiplierKey], SpecialMultiplier: values[seedanceSpecialMultiplierKey]}
	for _, value := range []string{p.OfficialMultiplier, p.SpecialMultiplier} {
		if err := validateSeedanceOverride(value); err != nil {
			return SeedancePricingPolicy{}, fmt.Errorf("invalid stored Seedance policy: %w", err)
		}
	}
	return p, nil
}

// A nil field is omitted; an explicit empty string restores inheritance. Only
// supplied keys enter the upsert, so concurrent edits to different fields survive.
func (s *SettingService) UpdateSeedancePricingPolicy(ctx context.Context, official, special *string) error {
	updates := make(map[string]string, 2)
	for key, value := range map[string]*string{seedanceOfficialMultiplierKey: official, seedanceSpecialMultiplierKey: special} {
		if value == nil {
			continue
		}
		if err := validateSeedanceOverride(*value); err != nil {
			return err
		}
		updates[key] = *value
	}
	if len(updates) == 0 {
		return nil
	}
	if err := s.settingRepo.SetMultiple(ctx, updates); err != nil {
		return err
	}
	s.notifyUpdate()
	return nil
}

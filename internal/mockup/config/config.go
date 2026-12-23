package config

import (
	"errors"
	"fmt"

	"github.com/knadh/koanf/v2"

	"github.com/tuannm99/podzone/pkg/pds3"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
)

type Config struct {
	Auth pdstoreauth.RPCConfig `mapstructure:"auth"`
	IAM  pdstoreauth.RPCConfig `mapstructure:"iam"`
	// GuestSecret is that of the Design service. Guests may read templates with it.
	GuestSecret string      `mapstructure:"guest_secret"`
	Storage     pds3.Config `mapstructure:"storage"`
	// DesignBucket belongs to the Design service and is in the same storage. We only read it.
	DesignBucket string `mapstructure:"design_bucket"`
	// Below WarnDPI the editor warns, below MinDPI a revision cannot be approved.
	WarnDPI float64 `mapstructure:"warn_dpi"`
	MinDPI  float64 `mapstructure:"min_dpi"`
	// MaxWaitingJobs is for each workspace.
	MaxWaitingJobs int `mapstructure:"max_waiting_jobs"`
}

func NewConfigFromKoanf(k *koanf.Koanf) (Config, error) {
	cfg := Config{
		Auth:           pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "50051"},
		IAM:            pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "50053"},
		WarnDPI:        150,
		MinDPI:         100,
		MaxWaitingJobs: 200,
	}
	if k == nil {
		return cfg, errors.New("koanf is nil")
	}
	if err := k.UnmarshalWithConf("mockup", &cfg, koanf.UnmarshalConf{Tag: "mapstructure"}); err != nil {
		return cfg, fmt.Errorf("unmarshal mockup config failed: %w", err)
	}
	if err := cfg.Storage.Validate(); err != nil {
		return cfg, fmt.Errorf("invalid config: mockup.%w", err)
	}
	if cfg.DesignBucket == "" {
		return cfg, errors.New("missing config: mockup.design_bucket")
	}
	if cfg.MinDPI <= 0 || cfg.WarnDPI < cfg.MinDPI || cfg.MaxWaitingJobs <= 0 {
		return cfg, errors.New("invalid config: mockup needs 0 < min_dpi <= warn_dpi and max_waiting_jobs > 0")
	}
	return cfg, nil
}

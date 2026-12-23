package config

import (
	"errors"
	"fmt"

	"github.com/knadh/koanf/v2"

	"github.com/tuannm99/podzone/pkg/pds3"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
)

type Config struct {
	Auth    pdstoreauth.RPCConfig `mapstructure:"auth"`
	IAM     pdstoreauth.RPCConfig `mapstructure:"iam"`
	Mockup  pdstoreauth.RPCConfig `mapstructure:"mockup"`
	Storage pds3.Config           `mapstructure:"storage"`
	// MaxWaitingChecks is for each workspace.
	MaxWaitingChecks int `mapstructure:"max_waiting_checks"`
	// MockupBucket held the designs before this service existed. Only `move-designs` uses it.
	MockupBucket string `mapstructure:"mockup_bucket"`
}

func NewConfigFromKoanf(k *koanf.Koanf) (Config, error) {
	cfg := Config{
		Auth:             pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "50051"},
		IAM:              pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "50053"},
		Mockup:           pdstoreauth.RPCConfig{GRPCHost: "localhost", GRPCPort: "50055"},
		MaxWaitingChecks: 200,
	}
	if k == nil {
		return cfg, errors.New("koanf is nil")
	}
	if err := k.UnmarshalWithConf("design", &cfg, koanf.UnmarshalConf{Tag: "mapstructure"}); err != nil {
		return cfg, fmt.Errorf("unmarshal design config failed: %w", err)
	}
	if err := cfg.Storage.Validate(); err != nil {
		return cfg, fmt.Errorf("invalid config: design.%w", err)
	}
	if cfg.MaxWaitingChecks <= 0 {
		return cfg, errors.New("invalid config: design needs max_waiting_checks > 0")
	}
	return cfg, nil
}

package config

import (
	"errors"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	Auth    RPCConfig     `mapstructure:"auth"`
	IAM     RPCConfig     `mapstructure:"iam"`
	Storage StorageConfig `mapstructure:"storage"`
	// Below WarnDPI the editor warns, below MinDPI a revision cannot be approved.
	WarnDPI float64 `mapstructure:"warn_dpi"`
	MinDPI  float64 `mapstructure:"min_dpi"`
	// MaxWaitingJobs is for each workspace.
	MaxWaitingJobs int `mapstructure:"max_waiting_jobs"`
}

type RPCConfig struct {
	JWTSecret string `mapstructure:"jwt_secret"`
	JWTKey    string `mapstructure:"jwt_key"`
	GRPCHost  string `mapstructure:"grpc_host"`
	GRPCPort  string `mapstructure:"grpc_port"`
}

func (c RPCConfig) Address() string { return c.GRPCHost + ":" + c.GRPCPort }

// StorageConfig is any storage with an S3 API.
type StorageConfig struct {
	Endpoint string `mapstructure:"endpoint"`
	// PublicEndpoint is the same storage as browsers reach it.
	PublicEndpoint string `mapstructure:"public_endpoint"`
	Region         string `mapstructure:"region"`
	Bucket         string `mapstructure:"bucket"`
	AccessKey      string `mapstructure:"access_key"`
	SecretKey      string `mapstructure:"secret_key"`
}

func NewConfigFromKoanf(k *koanf.Koanf) (Config, error) {
	cfg := Config{
		Auth:           RPCConfig{GRPCHost: "localhost", GRPCPort: "50051"},
		IAM:            RPCConfig{GRPCHost: "localhost", GRPCPort: "50053"},
		Storage:        StorageConfig{Region: "us-east-1"},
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
	storage := cfg.Storage
	if storage.Endpoint == "" || storage.Bucket == "" || storage.AccessKey == "" || storage.SecretKey == "" {
		return cfg, errors.New("missing config: mockup.storage needs endpoint, bucket, access_key and secret_key")
	}
	if storage.PublicEndpoint == "" {
		cfg.Storage.PublicEndpoint = storage.Endpoint
	}
	if cfg.MinDPI <= 0 || cfg.WarnDPI < cfg.MinDPI || cfg.MaxWaitingJobs <= 0 {
		return cfg, errors.New("invalid config: mockup needs 0 < min_dpi <= warn_dpi and max_waiting_jobs > 0")
	}
	return cfg, nil
}

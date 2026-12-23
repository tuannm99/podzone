package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/knadh/koanf/v2"

	"github.com/tuannm99/podzone/pkg/toolkit"
)

type Config struct {
	Auth                 RPCConfig      `mapstructure:"auth"`
	IAM                  RPCConfig      `mapstructure:"iam"`
	Partner              RPCConfig      `mapstructure:"partner"`
	Mockup               RPCConfig      `mapstructure:"mockup"`
	InternalServiceToken string         `mapstructure:"internal_service_token"`
	TenantDB             TenantDBConfig `mapstructure:"tenant_db"`
}

// TenantDBConfig configures pkg/pdtenantdb's connection pooling. See
// docs/07-problems/multitenancy-2026-07-23.md MT2 - previously this was
// never wired from config at all, so every environment silently got
// pdtenantdb's built-in defaults (10 open / 2 idle conns) regardless of
// load. Zero values here still fall back to those same defaults.
type TenantDBConfig struct {
	SharedDB                string `mapstructure:"shared_db"`
	ConnMaxLifetimeSeconds  int    `mapstructure:"conn_max_lifetime_seconds"`
	MaxOpenConns            int    `mapstructure:"max_open_conns"`
	MaxIdleConns            int    `mapstructure:"max_idle_conns"`
	MaxDedicatedPools       int    `mapstructure:"max_dedicated_pools"`
	DedicatedIdleTTLSeconds int    `mapstructure:"dedicated_idle_ttl_seconds"`

	// TenantRoleEnabled gates pdtenantdb.Config.TenantRoleEnabled (Phase 2 of
	// MT1 - see docs/09-pzep/PZEP-0015-backoffice-per-tenant-db-role-phase-2.md).
	// Off by default, same opt-in rollout shape as PZEP-0009's AppUser.
	TenantRoleEnabled bool `mapstructure:"tenant_role_enabled"`

	// PlacementCacheTTLSeconds gates pdtenantdb.Config.PlacementCacheTTL
	// (MT9, docs/07-problems/multitenancy-2026-07-23.md). Zero falls back
	// to the resolver's own 2-minute default.
	PlacementCacheTTLSeconds int `mapstructure:"placement_cache_ttl_seconds"`
}

func (c TenantDBConfig) PlacementCacheTTL() time.Duration {
	return time.Duration(c.PlacementCacheTTLSeconds) * time.Second
}

func (c TenantDBConfig) ConnMaxLifetime() time.Duration {
	return time.Duration(c.ConnMaxLifetimeSeconds) * time.Second
}

func (c TenantDBConfig) DedicatedIdleTTL() time.Duration {
	return time.Duration(c.DedicatedIdleTTLSeconds) * time.Second
}

type RPCConfig struct {
	JWTSecret string `mapstructure:"jwt_secret"`
	JWTKey    string `mapstructure:"jwt_key"`
	GRPCHost  string `mapstructure:"grpc_host"`
	GRPCPort  string `mapstructure:"grpc_port"`
}

func NewConfigFromKoanf(k *koanf.Koanf) (Config, error) {
	cfg := Config{}
	if k == nil {
		return cfg, fmt.Errorf("koanf is nil")
	}
	if err := k.Unmarshal("backoffice", &cfg); err != nil {
		return cfg, fmt.Errorf("unmarshal backoffice config failed: %w", err)
	}
	if token := toolkit.GetEnv("BACKOFFICE_INTERNAL_SERVICE_TOKEN", ""); token != "" {
		cfg.InternalServiceToken = token
	} else if strings.HasPrefix(cfg.InternalServiceToken, "${") {
		cfg.InternalServiceToken = ""
	}
	if cfg.Auth.JWTSecret == "" {
		cfg.Auth.JWTSecret = k.String("backoffice.auth.jwt_secret")
	}
	if cfg.Auth.JWTKey == "" {
		cfg.Auth.JWTKey = k.String("backoffice.auth.jwt_key")
	}
	if cfg.Auth.GRPCHost == "" {
		cfg.Auth.GRPCHost = k.String("backoffice.auth.grpc_host")
	}
	if cfg.Auth.GRPCPort == "" {
		cfg.Auth.GRPCPort = k.String("backoffice.auth.grpc_port")
	}
	if cfg.IAM.JWTSecret == "" {
		cfg.IAM.JWTSecret = k.String("backoffice.iam.jwt_secret")
	}
	if cfg.IAM.JWTKey == "" {
		cfg.IAM.JWTKey = k.String("backoffice.iam.jwt_key")
	}
	if cfg.IAM.GRPCHost == "" {
		cfg.IAM.GRPCHost = k.String("backoffice.iam.grpc_host")
	}
	if cfg.IAM.GRPCPort == "" {
		cfg.IAM.GRPCPort = k.String("backoffice.iam.grpc_port")
	}
	if cfg.Partner.JWTSecret == "" {
		cfg.Partner.JWTSecret = k.String("backoffice.partner.jwt_secret")
	}
	if cfg.Partner.JWTKey == "" {
		cfg.Partner.JWTKey = k.String("backoffice.partner.jwt_key")
	}
	if cfg.Partner.GRPCHost == "" {
		cfg.Partner.GRPCHost = k.String("backoffice.partner.grpc_host")
	}
	if cfg.Partner.GRPCPort == "" {
		cfg.Partner.GRPCPort = k.String("backoffice.partner.grpc_port")
	}
	if cfg.Mockup.GRPCHost == "" {
		cfg.Mockup.GRPCHost = k.String("backoffice.mockup.grpc_host")
	}
	if cfg.Mockup.GRPCPort == "" {
		cfg.Mockup.GRPCPort = k.String("backoffice.mockup.grpc_port")
	}
	if cfg.Auth.JWTSecret == "" {
		return cfg, fmt.Errorf("missing config: backoffice.auth.jwt_secret")
	}
	if cfg.Auth.GRPCHost == "" {
		cfg.Auth.GRPCHost = "localhost"
	}
	if cfg.Auth.GRPCPort == "" {
		cfg.Auth.GRPCPort = "50051"
	}
	if cfg.IAM.GRPCHost == "" {
		cfg.IAM.GRPCHost = cfg.Auth.GRPCHost
	}
	if cfg.IAM.GRPCPort == "" {
		cfg.IAM.GRPCPort = "50053"
	}
	if cfg.Partner.GRPCHost == "" {
		cfg.Partner.GRPCHost = "localhost"
	}
	if cfg.Partner.GRPCPort == "" {
		cfg.Partner.GRPCPort = "50054"
	}
	if cfg.Mockup.GRPCHost == "" {
		cfg.Mockup.GRPCHost = "localhost"
	}
	if cfg.Mockup.GRPCPort == "" {
		cfg.Mockup.GRPCPort = "50055"
	}
	return cfg, nil
}

package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

var _ outputport.OauthStateRepository = (*OauthStateRepositoryImpl)(nil)

type OauthStateRepoParams struct {
	fx.In
	RedisClient redis.Cmdable `name:"redis-auth"`
	Logger      pdlog.Logger
}

func NewOauthStateRepositoryImpl(p OauthStateRepoParams) *OauthStateRepositoryImpl {
	return &OauthStateRepositoryImpl{
		redisClient: p.RedisClient,
		logger:      p.Logger,
	}
}

type OauthStateRepositoryImpl struct {
	redisClient redis.Cmdable
	logger      pdlog.Logger
}

func (o *OauthStateRepositoryImpl) Take(key string) (string, error) {
	data, err := o.redisClient.GetDel(context.Background(), key).Result()
	if errors.Is(err, redis.Nil) {
		return "", entity.ErrOAuthSessionExpired
	}
	if err != nil {
		return "", fmt.Errorf("failed to take state: %w", err)
	}
	return data, nil
}

func (o *OauthStateRepositoryImpl) Set(key string, duration time.Duration) error {
	return o.SetValue(key, time.Now().String(), duration)
}

func (o *OauthStateRepositoryImpl) SetValue(key, value string, duration time.Duration) error {
	if err := o.redisClient.Set(context.Background(), key, value, duration).Err(); err != nil {
		return fmt.Errorf("error storing state: %w", err)
	}
	return nil
}

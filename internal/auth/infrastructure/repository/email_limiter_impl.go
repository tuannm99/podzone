package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/internal/auth/domain/outputport"
)

const (
	emailInterval    = time.Minute
	emailsPerHour    = 5
	emailLimitPrefix = "auth:email-limit:"
)

var _ outputport.EmailLimiter = (*EmailLimiterImpl)(nil)

type EmailLimiterImpl struct {
	redisClient redis.Cmdable
}

func NewEmailLimiterImpl(p OauthStateRepoParams) *EmailLimiterImpl {
	return &EmailLimiterImpl{redisClient: p.RedisClient}
}

func (l *EmailLimiterImpl) Allow(ctx context.Context, email string) (bool, error) {
	// The address itself stays out of Redis.
	key := emailLimitPrefix + entity.HashToken(strings.ToLower(strings.TrimSpace(email)))

	free, err := l.redisClient.SetNX(ctx, key+":minute", 1, emailInterval).Result()
	if err != nil {
		return false, fmt.Errorf("failed to count mails: %w", err)
	}
	if !free {
		return false, nil
	}

	// SetNX gives the counter its expiry, which Incr keeps.
	pipe := l.redisClient.TxPipeline()
	pipe.SetNX(ctx, key+":hour", 0, time.Hour)
	sent := pipe.Incr(ctx, key+":hour")
	if _, err := pipe.Exec(ctx); err != nil {
		return false, fmt.Errorf("failed to count mails: %w", err)
	}
	return sent.Val() <= emailsPerHour, nil
}

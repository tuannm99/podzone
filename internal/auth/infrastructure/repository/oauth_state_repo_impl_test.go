package repository

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/testkit"
)

func setupOauthStateRepo(t *testing.T) (*OauthStateRepositoryImpl, *redis.Client) {
	t.Helper()
	var client *redis.Client
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Skipf("skipping redis-backed oauth state repo test: %v", recovered)
			}
		}()
		client = testkit.RedisClient(t)
	}()
	if client == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.FlushDB(ctx).Err())

	repo := NewOauthStateRepositoryImpl(OauthStateRepoParams{
		RedisClient: client,
		Logger:      pdlog.NopLogger{},
	})
	return repo, client
}

func TestOauthStateRepository_Set_OK(t *testing.T) {
	repo, client := setupOauthStateRepo(t)

	key := "oauth:google:test"
	ttl := 2 * time.Minute

	err := repo.Set(key, ttl)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	val, err := client.Get(ctx, key).Result()
	require.NoError(t, err)
	require.NotEmpty(t, val)
}

func TestOauthStateRepository_Take_ReturnsValueOnce(t *testing.T) {
	repo, _ := setupOauthStateRepo(t)

	key := "oauth:google:test"
	require.NoError(t, repo.SetValue(key, "some-state", time.Minute))

	val, err := repo.Take(key)
	require.NoError(t, err)
	require.Equal(t, "some-state", val)

	val, err = repo.Take(key)
	require.ErrorIs(t, err, entity.ErrOAuthSessionExpired)
	require.Empty(t, val)
}

func TestOauthStateRepository_Take_RedisClosed(t *testing.T) {
	repo, client := setupOauthStateRepo(t)

	require.NoError(t, client.Close())

	_, err := repo.Take("oauth:error")
	require.Error(t, err)
	require.NotErrorIs(t, err, entity.ErrOAuthSessionExpired)
}

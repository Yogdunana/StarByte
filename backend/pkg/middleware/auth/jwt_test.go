package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestJWTConfig() *config.JWTConfig {
	return &config.JWTConfig{
		Secret:          "s3-test-secret",
		AccessTokenExp:  3600,
		RefreshTokenExp: 7200,
		Issuer:          "starbyte-test",
	}
}

func protectedRouter(cfg *config.JWTConfig, rdb *redis.Client) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(JWTAuth(cfg, rdb))
	r.GET("/protected", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	return r
}

func performProtectedRequest(r *gin.Engine, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// Redis 不可达时黑名单查询失败，必须按 fail-closed 拒绝（修复前会放行返回 200）。
func TestJWTAuth_RejectsWhenBlacklistUnavailable(t *testing.T) {
	cfg := newTestJWTConfig()
	token, _, err := GenerateAccessToken("u-1", "tester", nil, nil, cfg)
	require.NoError(t, err)

	rdb := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 100 * time.Millisecond,
		MaxRetries:  0,
	})
	defer func() { _ = rdb.Close() }()

	w := performProtectedRequest(protectedRouter(cfg, rdb), token)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// 黑名单可正常查询且未拉黑时，令牌照常放行。
func TestJWTAuth_AllowsTokenWhenBlacklistHealthy(t *testing.T) {
	cfg := newTestJWTConfig()
	token, _, err := GenerateAccessToken("u-1", "tester", nil, nil, cfg)
	require.NoError(t, err)

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	w := performProtectedRequest(protectedRouter(cfg, rdb), token)
	assert.Equal(t, http.StatusOK, w.Code)
}

// 已拉黑的令牌仍返回 401，保证黑名单主路径不被本次改动影响。
func TestJWTAuth_RejectsRevokedToken(t *testing.T) {
	cfg := newTestJWTConfig()
	token, _, err := GenerateAccessToken("u-1", "tester", nil, nil, cfg)
	require.NoError(t, err)
	claims, err := ParseToken(token, cfg)
	require.NoError(t, err)

	mr := miniredis.RunT(t)
	require.NoError(t, mr.Set("auth:blacklist:"+claims.ID, "1"))
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = rdb.Close() }()

	w := performProtectedRequest(protectedRouter(cfg, rdb), token)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

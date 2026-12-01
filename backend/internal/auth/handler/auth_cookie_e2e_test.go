package handler

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/auth/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRefreshCookieRoundTripWithJar 用真实 http.Client + CookieJar 走完整的
// 登录 → 刷新 → 登出链路，验证 Cookie 的 Path 作用域、自动携带与清除语义。
// 单元测试只检查 Set-Cookie 头，覆盖不到浏览器/Jar 的路径匹配行为。
func TestRefreshCookieRoundTripWithJar(t *testing.T) {
	stub := &cookieStubService{
		loginResp: &dto.LoginResponse{
			AccessToken:      "at-login",
			RefreshToken:     "rt-login",
			RefreshExpiresIn: 604800,
		},
		refreshResp: &dto.RefreshResponse{
			AccessToken:      "at-refreshed",
			RefreshToken:     "rt-rotated",
			RefreshExpiresIn: 604800,
		},
	}
	h := NewAuthHandler(stub)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/v1/auth/login", h.Login)
	router.POST("/api/v1/auth/refresh", h.RefreshToken)
	router.POST("/api/v1/auth/logout", h.Logout)

	srv := httptest.NewServer(router)
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar}

	// 1. 登录：服务端下发 refresh Cookie，客户端 Jar 自动保存
	resp, err := client.Post(srv.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"username":"alice","password":"Passw0rd1"}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	authURL, err := url.Parse(srv.URL + "/api/v1/auth/refresh")
	require.NoError(t, err)
	cookies := jar.Cookies(authURL)
	require.Len(t, cookies, 1, "Cookie Path 应覆盖 /api/v1/auth")
	assert.Equal(t, refreshCookieName, cookies[0].Name)
	assert.Equal(t, "rt-login", cookies[0].Value)

	// 2. 刷新：空 body，客户端靠 Cookie 自动携带
	resp, err = client.Post(srv.URL+"/api/v1/auth/refresh", "application/json", strings.NewReader(""))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()
	assert.Equal(t, "rt-login", stub.refreshGot, "刷新必须读取 Cookie 中的旧 token")
	cookies = jar.Cookies(authURL)
	require.Len(t, cookies, 1)
	assert.Equal(t, "rt-rotated", cookies[0].Value, "旋转后 Jar 中应是新 token")

	// 3. 登出：空 body，Cookie 自动携带；响应后 Jar 中的 refresh Cookie 必须消失
	resp, err = client.Post(srv.URL+"/api/v1/auth/logout", "application/json", strings.NewReader(""))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()
	assert.Equal(t, "rt-rotated", stub.logoutGot, "登出必须读取 Cookie 中的 refresh token")
	assert.Empty(t, jar.Cookies(authURL), "登出后浏览器侧不得残留 refresh Cookie")
}

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/auth/dto"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cookieStubService 在 casStubService 之上覆盖登录/刷新/登出三个方法，
// 用于验证 refresh token 的 Cookie 下发、轮换与清除。
type cookieStubService struct {
	casStubService
	loginResp   *dto.LoginResponse
	refreshResp *dto.RefreshResponse
	refreshGot  string
	refreshErr  error
	logoutGot   string
	logoutErr   error
}

func (s *cookieStubService) Login(context.Context, *dto.LoginRequest, string, string) (*dto.LoginResponse, error) {
	return s.loginResp, nil
}

func (s *cookieStubService) RefreshToken(_ context.Context, req *dto.RefreshTokenRequest, _, _ string) (*dto.RefreshResponse, error) {
	s.refreshGot = req.RefreshToken
	if s.refreshErr != nil {
		return nil, s.refreshErr
	}
	return s.refreshResp, nil
}

func (s *cookieStubService) Logout(_ context.Context, _, _, refreshToken string) error {
	s.logoutGot = refreshToken
	return s.logoutErr
}

func findCookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, ck := range w.Result().Cookies() {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func TestLogin_SetsRefreshCookie(t *testing.T) {
	h := NewAuthHandler(&cookieStubService{loginResp: &dto.LoginResponse{
		AccessToken:      "at-login",
		RefreshToken:     "rt-login",
		RefreshExpiresIn: 604800,
	}})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"Passw0rd1"}`))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req

	h.Login(c)

	require.Equal(t, http.StatusOK, w.Code)
	ck := findCookie(w, refreshCookieName)
	require.NotNil(t, ck, "登录成功必须下发 refresh Cookie")
	assert.Equal(t, "rt-login", ck.Value)
	assert.Equal(t, refreshCookiePath, ck.Path)
	assert.True(t, ck.HttpOnly, "refresh Cookie 必须 HttpOnly，前端脚本不可读")
	assert.Equal(t, http.SameSiteLaxMode, ck.SameSite)
	assert.Equal(t, 604800, ck.MaxAge)
	assert.False(t, ck.Secure, "HTTP 请求不应设置 Secure")
}

func TestLogin_SecureCookieOnHTTPS(t *testing.T) {
	h := NewAuthHandler(&cookieStubService{loginResp: &dto.LoginResponse{
		RefreshToken:     "rt-login",
		RefreshExpiresIn: 60,
	}})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"Passw0rd1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	c.Request = req

	h.Login(c)

	ck := findCookie(w, refreshCookieName)
	require.NotNil(t, ck)
	assert.True(t, ck.Secure, "反向代理终止 TLS 时 Cookie 必须带 Secure")
}

func TestRefreshToken_UsesCookieWhenBodyEmpty(t *testing.T) {
	stub := &cookieStubService{refreshResp: &dto.RefreshResponse{
		AccessToken:      "at-new",
		RefreshToken:     "rt-new",
		RefreshExpiresIn: 604800,
	}}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(""))
	req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "rt-cookie"})
	c.Request = req

	h.RefreshToken(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-cookie", stub.refreshGot, "空 body 时应从 Cookie 取 refresh token")
	ck := findCookie(w, refreshCookieName)
	require.NotNil(t, ck, "刷新成功后必须轮换 Cookie")
	assert.Equal(t, "rt-new", ck.Value)
	assert.Equal(t, 604800, ck.MaxAge)
}

func TestRefreshToken_BodyTakesPrecedence(t *testing.T) {
	stub := &cookieStubService{refreshResp: &dto.RefreshResponse{RefreshToken: "rt-new"}}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh",
		strings.NewReader(`{"refresh_token":"rt-body"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "rt-cookie"})
	c.Request = req

	h.RefreshToken(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-body", stub.refreshGot, "移动端 body 传参必须优先，保持兼容")
}

func TestRefreshToken_NoTokenRejected(t *testing.T) {
	stub := &cookieStubService{refreshResp: &dto.RefreshResponse{RefreshToken: "rt-new"}}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(""))

	h.RefreshToken(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseEnvelope(t, w)
	assert.Equal(t, response.CodeRefreshTokenInvalid, resp.Code)
	assert.Equal(t, "", stub.refreshGot, "无凭据时不得调用 service")
}

func TestLogout_ClearsRefreshCookie(t *testing.T) {
	stub := &cookieStubService{}
	h := NewAuthHandler(stub)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", "rid")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", strings.NewReader(""))
	req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: "rt-cookie"})
	c.Request = req

	h.Logout(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-cookie", stub.logoutGot, "登出应从 Cookie 取 refresh token")
	raw := w.Header().Get("Set-Cookie")
	assert.Contains(t, raw, refreshCookieName+"=")
	assert.Contains(t, raw, "Max-Age=0", "登出必须立即失效浏览器侧的 refresh Cookie")
}

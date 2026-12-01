package handler

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"fmt"

	"github.com/Yogdunana/StarByte/backend/internal/monitor/service"
	rbacService "github.com/Yogdunana/StarByte/backend/internal/rbac/service"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/logger"
	authmiddleware "github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	monitorWriteTimeout = 10 * time.Second
	monitorReadIdle     = 60 * time.Second
	defaultPushInterval = 5 * time.Second
	// wsTokenSubprotocol is echoed back during the handshake; the access token
	// follows it as the second requested subprotocol value.
	wsTokenSubprotocol = "starbyte.v1"
)

// WSMessage is a client frame on /ws/monitor.
type WSMessage struct {
	Type string `json:"type"`
}

// WSResponse is a server frame on /ws/monitor.
type WSResponse struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// WSHandler pushes monitor snapshots after JWT + monitor:read.
type WSHandler struct {
	svc      service.Service
	jwt      *config.JWTConfig
	cache    rbacService.PermissionCacheService
	rdb      *redis.Client
	upgrader websocket.Upgrader
	interval time.Duration
}

// NewWSHandler builds /ws/monitor. Empty allowedOrigins permits any Origin (dev).
func NewWSHandler(svc service.Service, jwt *config.JWTConfig, cache rbacService.PermissionCacheService, allowedOrigins []string) *WSHandler {
	originSet := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		originSet[origin] = true
	}
	return &WSHandler{
		svc:   svc,
		jwt:   jwt,
		cache: cache,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			Subprotocols:    []string{wsTokenSubprotocol},
			CheckOrigin: func(r *http.Request) bool {
				return checkMonitorWSOrigin(r, originSet)
			},
		},
		interval: defaultPushInterval,
	}
}

// WithRedis enables logout-blacklist checks (same key as JWTAuth).
func (h *WSHandler) WithRedis(rdb *redis.Client) *WSHandler {
	if h != nil {
		h.rdb = rdb
	}
	return h
}

// RegisterWSRoute mounts GET /ws/monitor on the engine (auth is inside the handler).
func RegisterWSRoute(r gin.IRouter, h *WSHandler) {
	r.GET("/ws/monitor", h.HandleConnection)
}

func checkMonitorWSOrigin(r *http.Request, allowed map[string]bool) bool {
	if len(allowed) == 0 {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if allowed[origin] {
		return true
	}
	return originMatchesRequestHost(origin, r.Host)
}

func originMatchesRequestHost(origin, reqHost string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(stripHostPort(u.Host), stripHostPort(reqHost))
}

func stripHostPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}
	return host
}

// extractWSToken reads the access token from the handshake. Browsers cannot set
// Authorization on a WebSocket, so the token rides in Sec-WebSocket-Protocol;
// native clients may still use Authorization. ?token= is rejected on purpose:
// URL query leaks into proxy access logs and Referer.
func extractWSToken(c *gin.Context) string {
	if protocols := websocket.Subprotocols(c.Request); len(protocols) == 2 && protocols[0] == wsTokenSubprotocol {
		return protocols[1]
	}
	authHeader := c.GetHeader("Authorization")
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		return authHeader[7:]
	}
	return ""
}

func wsAuthFail(msg string) *response.AppError {
	return &response.AppError{
		Code:       response.CodeMonitorWSAuthFail,
		Message:    msg,
		HTTPStatus: http.StatusUnauthorized,
	}
}

func (h *WSHandler) validateAccessToken(ctx context.Context, token string) (*authmiddleware.Claims, error) {
	claims, err := authmiddleware.ParseToken(token, h.jwt)
	if err != nil || claims == nil {
		return nil, wsAuthFail("WebSocket 认证失败：Token 无效或已过期")
	}
	if claims.TokenType != authmiddleware.AccessTokenType {
		return nil, wsAuthFail("WebSocket 认证失败：Token 类型无效")
	}
	if h.rdb != nil && claims.ID != "" {
		n, berr := h.rdb.Exists(ctx, fmt.Sprintf("auth:blacklist:%s", claims.ID)).Result()
		if berr == nil && n > 0 {
			return nil, wsAuthFail("WebSocket 认证失败：Token 已失效")
		}
	}
	return claims, nil
}

func (h *WSHandler) allowMonitorRead(ctx context.Context, userID uuid.UUID) error {
	if h.cache == nil {
		return &response.AppError{
			Code:       response.CodeMonitorWSForbidden,
			Message:    "权限缓存不可用",
			HTTPStatus: http.StatusForbidden,
		}
	}
	perms, isSuper, err := h.cache.GetUserPermissionsAndSuperAdmin(ctx, userID)
	if err != nil {
		return err
	}
	if isSuper {
		return nil
	}
	for _, p := range perms {
		if p == "monitor:read" || p == "*" {
			return nil
		}
	}
	return &response.AppError{
		Code:       response.CodeMonitorWSForbidden,
		Message:    "权限不足: monitor:read",
		HTTPStatus: http.StatusForbidden,
	}
}

// HandleConnection GET /ws/monitor
func (h *WSHandler) HandleConnection(c *gin.Context) {
	token := extractWSToken(c)
	if token == "" {
		response.Error(c, wsAuthFail("WebSocket 认证失败：缺少 Token"))
		return
	}
	if h.jwt == nil {
		response.Error(c, wsAuthFail("WebSocket 认证失败：未配置签发密钥"))
		return
	}
	claims, err := h.validateAccessToken(c.Request.Context(), token)
	if err != nil {
		response.Error(c, err)
		return
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		response.Error(c, wsAuthFail("WebSocket 认证失败：无效的用户标识"))
		return
	}
	if err := h.allowMonitorRead(c.Request.Context(), userID); err != nil {
		response.Error(c, err)
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error("monitor websocket upgrade failed",
			zap.String("user_id", userID.String()),
			zap.Error(err))
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	writer := &safeWS{conn: conn}
	if err := writer.writeJSON(WSResponse{Type: "auth_result", Data: map[string]bool{"success": true}}); err != nil {
		_ = conn.Close()
		return
	}

	go func() {
		defer cancel()
		h.readLoop(ctx, cancel, conn, writer)
	}()
	go h.pushLoop(ctx, cancel, writer)

	<-ctx.Done()
	if err := conn.Close(); err != nil {
		logger.Error("monitor websocket close failed",
			zap.String("user_id", userID.String()),
			zap.Error(err))
	}
}

type safeWS struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (s *safeWS) writeJSON(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(monitorWriteTimeout))
	return s.conn.WriteJSON(v)
}

func (h *WSHandler) readLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, writer *safeWS) {
	_ = conn.SetReadDeadline(time.Now().Add(monitorReadIdle))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(monitorReadIdle))
		return nil
	})
	for {
		select {
		case <-ctx.Done():
			return
		default:
			var msg WSMessage
			if err := conn.ReadJSON(&msg); err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					logger.Error("monitor websocket read error", zap.Error(err))
				}
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(monitorReadIdle))
			if msg.Type == "ping" {
				if err := writer.writeJSON(WSResponse{Type: "pong"}); err != nil {
					cancel()
					return
				}
			}
		}
	}
}

func (h *WSHandler) pushLoop(ctx context.Context, cancel context.CancelFunc, writer *safeWS) {
	interval := h.interval
	if interval <= 0 {
		interval = defaultPushInterval
	}
	if err := h.pushSnapshot(ctx, writer); err != nil {
		cancel()
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := h.pushSnapshot(ctx, writer); err != nil {
				cancel()
				return
			}
		}
	}
}

func (h *WSHandler) pushSnapshot(ctx context.Context, writer *safeWS) error {
	if h.svc == nil {
		return nil
	}
	snap := h.svc.Snapshot(ctx)
	if err := writer.writeJSON(WSResponse{Type: "snapshot", Data: snap}); err != nil {
		logger.Error("monitor websocket push failed", zap.Error(err))
		return err
	}
	return nil
}

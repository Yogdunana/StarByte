package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/notification/service"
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
	heartbeatInterval = 30 * time.Second
	writeTimeout      = 10 * time.Second
	// wsTokenSubprotocol is echoed back during the handshake; the access token
	// follows it as the second requested subprotocol value.
	wsTokenSubprotocol = "starbyte.v1"
)

// WSMessage WebSocket 消息协议
type WSMessage struct {
	Type     string          `json:"type"`
	Token    string          `json:"token,omitempty"`
	Channels []string        `json:"channels,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
}

// WSResponse WebSocket 响应消息
type WSResponse struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// WSHandler WebSocket 连接处理器
type WSHandler struct {
	hub       service.HubManager
	jwtConfig *config.JWTConfig
	upgrader  websocket.Upgrader
	rdb       *redis.Client
}

// WithRedis enables logout/revoke blacklist checks for access tokens, using the
// same key as JWTAuth ("auth:blacklist:<jti>"). When rdb is nil the check is
// skipped (nil-safe), mirroring monitor's WS handler.
func (h *WSHandler) WithRedis(rdb *redis.Client) *WSHandler {
	if h != nil {
		h.rdb = rdb
	}
	return h
}

// NewWSHandler 创建 WebSocket 处理器
// allowedOrigins 为空时允许所有来源（开发模式）；非空时允许空 Origin、
// CORS 白名单中的来源，以及与请求 Host 同主机的 Origin（忽略端口差异）。
func NewWSHandler(hub service.HubManager, jwtConfig *config.JWTConfig, allowedOrigins []string) *WSHandler {
	originSet := make(map[string]bool)
	for _, origin := range allowedOrigins {
		originSet[origin] = true
	}
	return &WSHandler{
		hub:       hub,
		jwtConfig: jwtConfig,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			Subprotocols:    []string{wsTokenSubprotocol},
			CheckOrigin: func(r *http.Request) bool {
				return checkWSOrigin(r, originSet)
			},
		},
	}
}

// checkWSOrigin 校验 WebSocket 升级请求的 Origin。
// 允许：空 Origin、开发模式（白名单为空）、CORS 白名单命中、与请求 Host 同主机。
func checkWSOrigin(r *http.Request, allowed map[string]bool) bool {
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
	if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
		return authHeader[7:]
	}
	return ""
}

// HandleConnection GET /ws/notifications
func (h *WSHandler) HandleConnection(c *gin.Context) {
	// 1. 认证：优先握手子协议，其次 Authorization header
	token := extractWSToken(c)

	if token == "" {
		c.JSON(http.StatusUnauthorized, response.Response{
			Code:    response.CodeNotificationWSAuthFail,
			Message: "WebSocket 认证失败：缺少 Token",
		})
		return
	}

	// 2. 验证 JWT
	claims, err := authmiddleware.ParseToken(token, h.jwtConfig)
	if err != nil || claims == nil {
		c.JSON(http.StatusUnauthorized, response.Response{
			Code:    response.CodeNotificationWSAuthFail,
			Message: "WebSocket 认证失败：Token 无效或已过期",
		})
		return
	}

	// 2b. 吊销黑名单校验：已改密/已登出的 access token 不能建立连接。
	// 与 monitor 的 WS 处理一致；rdb 为 nil 时跳过（nil-safe）。
	if h.rdb != nil && claims.ID != "" {
		n, berr := h.rdb.Exists(c.Request.Context(), fmt.Sprintf("auth:blacklist:%s", claims.ID)).Result()
		if berr == nil && n > 0 {
			c.JSON(http.StatusUnauthorized, response.Response{
				Code:    response.CodeNotificationWSAuthFail,
				Message: "WebSocket 认证失败：Token 已失效",
			})
			return
		}
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, response.Response{
			Code:    response.CodeNotificationWSAuthFail,
			Message: "WebSocket 认证失败：无效的用户标识",
		})
		return
	}

	// 3. 升级为 WebSocket 连接
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error("websocket upgrade failed",
			zap.String("user_id", userID.String()),
			zap.Error(err))
		return
	}

	// 4. 注册连接
	h.hub.RegisterClient(userID, conn)

	// 5. 发送认证成功消息
	authResp := WSResponse{
		Type: "auth_result",
		Data: map[string]bool{"success": true},
	}
	_ = conn.WriteJSON(authResp)

	// 6. 启动读写协程
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 读协程：处理客户端消息（心跳/订阅）
	go func() {
		defer cancel()
		h.readLoop(ctx, conn, userID)
		h.hub.UnregisterClient(userID, conn)
	}()

	// 写协程：心跳检测
	go h.writeLoop(ctx, conn, userID)

	// 等待读协程退出
	<-ctx.Done()
	if err := conn.Close(); err != nil {
		logger.Error("websocket conn close failed",
			zap.String("user_id", userID.String()),
			zap.Error(err))
	}
}

// readLoop 读取客户端消息
func (h *WSHandler) readLoop(ctx context.Context, conn *websocket.Conn, userID uuid.UUID) {
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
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
					logger.Error("websocket read error",
						zap.String("user_id", userID.String()),
						zap.Error(err))
				}
				return
			}

			switch msg.Type {
			case "ping":
				pong := WSResponse{Type: "pong"}
				_ = conn.WriteJSON(pong)
			case "subscribe":
				resp := WSResponse{
					Type: "subscribe_result",
					Data: map[string]bool{"success": true},
				}
				_ = conn.WriteJSON(resp)
			}
		}
	}
}

// writeLoop 心跳检测
func (h *WSHandler) writeLoop(ctx context.Context, conn *websocket.Conn, userID uuid.UUID) {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

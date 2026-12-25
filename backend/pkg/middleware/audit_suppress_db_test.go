package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/pkg/testutil"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func countAuditByRequestID(t *testing.T, db *gorm.DB, requestID string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(&AuditLogEntry{}).Where("request_id = ?", requestID).Count(&n).Error)
	return n
}

// TestAuditLogSkipsWhenBusinessAudited 验证：
//   - 业务事务已写审计的请求不再被通用中间件重复记录；
//   - 未标记的请求（其他模块）仍按原行为记录审计。
func TestAuditLogSkipsWhenBusinessAudited(t *testing.T) {
	db := testutil.OpenPostgres(t)

	var tables int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM information_schema.tables WHERE table_name = 'audit_logs'`,
	).Scan(&tables).Error)
	if tables == 0 {
		t.Skip("audit_logs 表不存在（本地未执行迁移），跳过 DB 集成测试")
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("request_id", c.GetHeader("X-Test-Request-Id"))
		c.Next()
	})
	r.Use(AuditLog(db))
	r.PUT("/api/v1/workspace/templates/:id/activate", func(c *gin.Context) {
		MarkBusinessAudited(c)
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})
	r.PUT("/api/v1/leave/applications/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})

	markedRID := "ut-ws-audit-marked-" + uuid.NewString()
	plainRID := "ut-ws-audit-plain-" + uuid.NewString()
	t.Cleanup(func() {
		db.Where("request_id IN ?", []string{markedRID, plainRID}).Delete(&AuditLogEntry{})
	})

	do := func(path, rid string) {
		req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"x":1}`))
		req.Header.Set("X-Test-Request-Id", rid)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}

	do("/api/v1/workspace/templates/"+uuid.NewString()+"/activate", markedRID)
	do("/api/v1/leave/applications/"+uuid.NewString(), plainRID)

	// 等待异步审计写入完成（CloseAuditWriter 会关闭 channel 并等待队列排空）
	CloseAuditWriter()

	assert.Equal(t, int64(0), countAuditByRequestID(t, db, markedRID),
		"已标记业务审计的请求不得被中间件重复记录")
	assert.Equal(t, int64(1), countAuditByRequestID(t, db, plainRID),
		"其他模块的审计行为不得受影响")
}

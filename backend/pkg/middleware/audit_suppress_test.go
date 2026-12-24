package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestBusinessAuditedFlag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	assert.False(t, IsBusinessAudited(c), "默认不得抑制通用审计")

	MarkBusinessAudited(c)
	assert.True(t, IsBusinessAudited(c), "标记后应跳过通用审计")
}

func TestBusinessAuditedNilContextSafe(t *testing.T) {
	assert.False(t, IsBusinessAudited(nil))
	assert.NotPanics(t, func() { MarkBusinessAudited(nil) })
}

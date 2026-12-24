package middleware

import "github.com/gin-gonic/gin"

const auditCtxBusinessAudited = "audit_business_audited"

// MarkBusinessAudited 标记本次请求的业务审计已由业务事务写入。
//
// 使用约束（workspace-template 阶段 2 约定）：
//   - 只能在业务事务成功提交之后调用；事务失败时不得调用，
//     以保证失败请求继续由 AuditLog 中间件记录；
//   - 调用后 AuditLog 中间件跳过本次请求的通用审计，避免同一操作
//     在 audit_logs 中出现两条记录。
func MarkBusinessAudited(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(auditCtxBusinessAudited, true)
}

// IsBusinessAudited 报告本次请求是否已由业务事务写入审计。
func IsBusinessAudited(c *gin.Context) bool {
	if c == nil {
		return false
	}
	return c.GetBool(auditCtxBusinessAudited)
}

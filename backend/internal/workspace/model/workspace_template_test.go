package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWorkspaceTemplateTableName(t *testing.T) {
	assert.Equal(t, "workspace_templates", WorkspaceTemplate{}.TableName())
}

// MenuConfig 以 json.RawMessage 原样透传存储/读取，
// 结构语义（visible 三态、group_key）由 dto 层与阶段 2 服务层负责。
func TestWorkspaceTemplateMenuConfigRawPassthrough(t *testing.T) {
	raw := `[]`
	rec := WorkspaceTemplate{MenuConfig: json.RawMessage(raw)}
	assert.Equal(t, raw, string(rec.MenuConfig))

	raw = `[{"path":"/task","visible":false,"group_key":"collab"}]`
	rec = WorkspaceTemplate{MenuConfig: json.RawMessage(raw)}
	assert.True(t, json.Valid(rec.MenuConfig))
	assert.Contains(t, string(rec.MenuConfig), `"visible":false`)
}

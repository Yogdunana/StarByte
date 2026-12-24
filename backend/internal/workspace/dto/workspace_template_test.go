package dto

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boolPtr(b bool) *bool { return &b }

// Visible 三态语义：显式 false 必须保留；未设置（nil）不输出键且等价默认显示。
func TestMenuConfigItemVisibleSemantics(t *testing.T) {
	b, err := json.Marshal(MenuConfigItem{Path: "/task", Visible: boolPtr(false), GroupKey: "collab"})
	require.NoError(t, err)
	assert.Contains(t, string(b), `"visible":false`, "显式 false 必须写入 JSON")

	b, err = json.Marshal(MenuConfigItem{Path: "/member", GroupKey: "recruit"})
	require.NoError(t, err)
	assert.NotContains(t, string(b), "visible", "未设置 visible 时不输出该键（默认显示）")

	var item MenuConfigItem
	require.NoError(t, json.Unmarshal([]byte(`{"path":"/task","group_key":"collab"}`), &item))
	assert.Nil(t, item.Visible, "缺失 visible 反序列化后应为 nil")
	assert.Equal(t, "/task", item.Path)
	assert.Equal(t, "collab", item.GroupKey)

	require.NoError(t, json.Unmarshal([]byte(`{"path":"/task","visible":false}`), &item))
	require.NotNil(t, item.Visible)
	assert.False(t, *item.Visible)

	require.NoError(t, json.Unmarshal([]byte(`{"path":"/task","visible":true}`), &item))
	require.NotNil(t, item.Visible)
	assert.True(t, *item.Visible)
}

func TestTemplateResponseJSONShape(t *testing.T) {
	raw := json.RawMessage(`[{"path":"/dashboard","visible":true,"group_key":"work"}]`)
	resp := TemplateResponse{
		ID:         "11111111-1111-1111-1111-111111111111",
		Code:       "default",
		Name:       "默认模板",
		IsSystem:   true,
		IsActive:   true,
		MenuConfig: raw,
	}
	b, err := json.Marshal(resp)
	require.NoError(t, err)
	s := string(b)
	for _, key := range []string{`"id"`, `"code"`, `"name"`, `"is_system"`, `"is_active"`, `"menu_config"`, `"created_at"`, `"updated_at"`} {
		assert.Contains(t, s, key)
	}
}

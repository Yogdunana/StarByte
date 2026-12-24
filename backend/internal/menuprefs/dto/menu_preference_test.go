package dto

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Validate 请求体约束：preferences 至少一条、menu_code 必填且不超长、
// sort_order 不允许为负。后端不能只依赖前端校验（PRD §3.3 / MP-004）。
//
// 这里直接复用 gin 的 binding 校验器（其 validator 读取 binding 标签），
// 保证测试与实际请求绑定行为一致，而不是另建一个 validator 实例。
func TestUpdateMenuPreferencesRequestValidation(t *testing.T) {
	valid := UpdateMenuPreferencesRequest{
		ExpectedVersion: 0,
		Preferences: []MenuPreferenceItem{
			{MenuCode: "/task", Enabled: true, SortOrder: 0},
			{MenuCode: "/files", Enabled: false, SortOrder: 1},
		},
	}
	require.NoError(t, binding.Validator.ValidateStruct(valid))

	cases := []struct {
		name string
		req  UpdateMenuPreferencesRequest
	}{
		{"缺少 preferences", UpdateMenuPreferencesRequest{ExpectedVersion: 0}},
		{"preferences 为空数组", UpdateMenuPreferencesRequest{Preferences: []MenuPreferenceItem{}}},
		{"menu_code 为空", UpdateMenuPreferencesRequest{Preferences: []MenuPreferenceItem{{MenuCode: ""}}}},
		{"menu_code 超长", UpdateMenuPreferencesRequest{Preferences: []MenuPreferenceItem{
			{MenuCode: "/" + strings.Repeat("a", 100)},
		}}},
		{"sort_order 为负", UpdateMenuPreferencesRequest{Preferences: []MenuPreferenceItem{
			{MenuCode: "/task", SortOrder: -1},
		}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Error(t, binding.Validator.ValidateStruct(tc.req))
		})
	}

	// expected_version 为负同样拒绝
	assert.Error(t, binding.Validator.ValidateStruct(UpdateMenuPreferencesRequest{
		ExpectedVersion: -1,
		Preferences:     []MenuPreferenceItem{{MenuCode: "/task"}},
	}))
}

// 读取响应：无覆盖记录时必须输出 version=0 与空数组（而非 null），
// 前端据此回退模板默认菜单。
func TestMenuPreferencesResponseJSONShape(t *testing.T) {
	resp := MenuPreferencesResponse{
		Version:     0,
		Preferences: []MenuPreferenceResponse{},
	}
	b, err := json.Marshal(resp)
	require.NoError(t, err)
	assert.JSONEq(t, `{"version":0,"preferences":[]}`, string(b))

	resp = MenuPreferencesResponse{
		Version: 3,
		Preferences: []MenuPreferenceResponse{
			{MenuCode: "/task", Enabled: true, SortOrder: 1},
			{MenuCode: "/files", Enabled: false, SortOrder: 2},
		},
	}
	b, err = json.Marshal(resp)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"version":3`)
	assert.Contains(t, string(b), `"menu_code":"/files"`)
	assert.Contains(t, string(b), `"enabled":false`)

	var back MenuPreferencesResponse
	require.NoError(t, json.Unmarshal(b, &back))
	assert.Len(t, back.Preferences, 2)
	assert.False(t, back.Preferences[1].Enabled)
}

func TestSaveMenuPreferencesResponseJSONShape(t *testing.T) {
	b, err := json.Marshal(SaveMenuPreferencesResponse{Version: 4, RequestID: "req-1"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"version":4,"request_id":"req-1"}`, string(b))
}

// 请求体反序列化：字段名与 PRD §7.3 示意结构一致。
func TestUpdateMenuPreferencesRequestJSON(t *testing.T) {
	body := `{"expected_version":3,"preferences":[{"menu_code":"/task","enabled":true,"sort_order":1}]}`
	var req UpdateMenuPreferencesRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))
	assert.Equal(t, int64(3), req.ExpectedVersion)
	require.Len(t, req.Preferences, 1)
	assert.Equal(t, "/task", req.Preferences[0].MenuCode)
	assert.True(t, req.Preferences[0].Enabled)
	assert.Equal(t, 1, req.Preferences[0].SortOrder)
}

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/workspace/dto"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func boolPtr(b bool) *bool { return &b }

func errorCode(err error) int {
	var appErr *response.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return 0
}

func TestMarshalMenuConfigValid(t *testing.T) {
	payload, err := marshalMenuConfig([]dto.MenuConfigItem{
		{Path: " /dashboard ", Visible: boolPtr(true), GroupKey: " work "},
		{Path: "/interview", Visible: boolPtr(false), GroupKey: "recruit"},
		{Path: "/task"},
	})
	require.NoError(t, err)

	var items []dto.MenuConfigItem
	require.NoError(t, json.Unmarshal(payload, &items))
	require.Len(t, items, 3)

	assert.Equal(t, "/dashboard", items[0].Path, "path 应去除首尾空白")
	assert.Equal(t, "work", items[0].GroupKey, "group_key 应去除首尾空白")
	require.NotNil(t, items[0].Visible)
	assert.True(t, *items[0].Visible)

	require.NotNil(t, items[1].Visible)
	assert.False(t, *items[1].Visible, "显式 false 必须保留")

	// 未设置 visible 时不写入该键，表示模板默认显示
	assert.NotContains(t, string(payload), `"path":"/task","visible"`)
	assert.Nil(t, items[2].Visible)
}

func TestMarshalMenuConfigEmptyAllowed(t *testing.T) {
	payload, err := marshalMenuConfig(nil)
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(payload))
}

func TestMarshalMenuConfigRejects(t *testing.T) {
	tooMany := make([]dto.MenuConfigItem, 0, maxMenuConfigItems+1)
	for i := 0; i <= maxMenuConfigItems; i++ {
		tooMany = append(tooMany, dto.MenuConfigItem{Path: fmt.Sprintf("/p%d", i)})
	}
	longPath := "/" + strings.Repeat("a", 255)

	cases := []struct {
		name  string
		items []dto.MenuConfigItem
	}{
		{"空 path", []dto.MenuConfigItem{{Path: "  "}}},
		{"缺少前导斜杠", []dto.MenuConfigItem{{Path: "task"}}},
		{"path 含空白", []dto.MenuConfigItem{{Path: "/ta sk"}}},
		{"path 过长", []dto.MenuConfigItem{{Path: longPath}}},
		{"重复 path", []dto.MenuConfigItem{{Path: "/task"}, {Path: "/task"}}},
		{"group_key 非法", []dto.MenuConfigItem{{Path: "/task", GroupKey: "Work"}}},
		{"group_key 过长", []dto.MenuConfigItem{{Path: "/task", GroupKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}},
		{"数量超限", tooMany},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := marshalMenuConfig(tc.items)
			require.Error(t, err)
			assert.Equal(t, response.CodeWorkspaceCfgInvalid, errorCode(err), "必须返回 35004")
		})
	}
}

func TestCodePattern(t *testing.T) {
	valid := []string{"school", "school-2026", "school_v2", "A1", "default"}
	for _, c := range valid {
		assert.True(t, codePattern.MatchString(c), "应接受: %s", c)
	}
	invalid := []string{"", "-school", "_school", "学 校", "a b", strings.Repeat("a", 60)}
	for _, c := range invalid {
		assert.False(t, codePattern.MatchString(c), "应拒绝: %q", c)
	}
}

func TestGroupKeyPattern(t *testing.T) {
	assert.True(t, groupKeyPattern.MatchString("work"))
	assert.True(t, groupKeyPattern.MatchString("collab_2"))
	assert.False(t, groupKeyPattern.MatchString("Work"))
	assert.False(t, groupKeyPattern.MatchString("2work"))
	assert.False(t, groupKeyPattern.MatchString(""))
}

func TestNewAuditEntryFields(t *testing.T) {
	info := AuditInfo{
		Username:  "tester",
		RequestID: "rid-1",
		IP:        "127.0.0.1",
		UserAgent: "ut",
		Method:    "PUT",
		Path:      "/api/v1/system/workspace-templates/x/activate",
	}
	entry := newAuditEntry(info, "ACTIVATE", "workspace_template", "entity-1")

	assert.Equal(t, "workspace", entry.Module)
	assert.Equal(t, "ACTIVATE", entry.Action)
	assert.Equal(t, "workspace_template", entry.EntityType)
	assert.Equal(t, "entity-1", entry.EntityID)
	assert.Equal(t, "PUT /api/v1/system/workspace-templates/x/activate", entry.Operation)
	assert.Equal(t, "rid-1", entry.RequestID)
	assert.Equal(t, "tester", entry.Username)
	assert.False(t, entry.CreatedAt.IsZero())
	// 事务内审计无法获知最终响应状态，按约定留空
	assert.Zero(t, entry.ResponseStatus)
	assert.Zero(t, entry.DurationMs)
}

func TestNewAuditEntryFallbackOperation(t *testing.T) {
	entry := newAuditEntry(AuditInfo{}, "DELETE", "workspace_template", "id-1")
	assert.Equal(t, "DELETE workspace_template", entry.Operation)
}

func TestMapActivateError(t *testing.T) {
	assert.Equal(t, response.CodeWorkspaceTplNotFound,
		errorCode(mapActivateError(gorm.ErrRecordNotFound)), "未命中应映射 35001")
	assert.Equal(t, response.CodeWorkspaceActivateBusy,
		errorCode(mapActivateError(&pgconn.PgError{Code: "23505"})), "唯一索引冲突应映射 35005")

	boom := errors.New("db down")
	assert.Same(t, boom, mapActivateError(boom), "其余错误应原样返回")
}

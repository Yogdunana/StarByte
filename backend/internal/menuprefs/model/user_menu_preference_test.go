package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUserMenuPreferenceTableName(t *testing.T) {
	assert.Equal(t, "user_menu_preferences", UserMenuPreference{}.TableName())
}

// 零值语义：新建行默认为「显示、排序 0、版本 0」，
// 与迁移中的列默认值保持一致（enabled=true / sort_order=0 / version=0）。
func TestUserMenuPreferenceZeroValues(t *testing.T) {
	var rec UserMenuPreference
	assert.False(t, rec.Enabled, "结构体零值由调用方显式赋值，不应依赖结构体默认")
	assert.Equal(t, 0, rec.SortOrder)
	assert.Equal(t, int64(0), rec.Version)
}

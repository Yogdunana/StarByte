package dto

// MenuPreferenceItem 单条个人菜单偏好（保存请求的数组元素）。
//
// MenuCode 取值为 routes.tsx 中真实存在的顶层菜单 path（如 /task）；
// Enabled=false 只代表个人隐藏，不改变角色权限；
// SortOrder 为个人展示顺序，同一用户内升序。
type MenuPreferenceItem struct {
	MenuCode  string `json:"menu_code" binding:"required,max=100"`
	Enabled   bool   `json:"enabled"`
	SortOrder int    `json:"sort_order" binding:"min=0"`
}

// UpdateMenuPreferencesRequest 保存个人菜单偏好（PUT /me/menu-preferences）。
//
// ExpectedVersion 为客户端读取到的用户级配置版本，用于乐观锁：
// 与服务端当前版本不一致时拒绝覆盖并返回版本冲突（PRD MP-009）。
// 首次保存时传 0。
type UpdateMenuPreferencesRequest struct {
	ExpectedVersion int64                `json:"expected_version" binding:"min=0"`
	Preferences     []MenuPreferenceItem `json:"preferences" binding:"required,min=1,dive"`
}

// MenuPreferenceResponse 单条偏好响应。
type MenuPreferenceResponse struct {
	MenuCode  string `json:"menu_code"`
	Enabled   bool   `json:"enabled"`
	SortOrder int    `json:"sort_order"`
}

// MenuPreferencesResponse 读取个人菜单偏好（GET /me/menu-preferences）。
//
// 无任何覆盖记录时 Version=0 且 Preferences 为空数组，
// 语义为「全部使用当前工作空间模板默认配置」。
type MenuPreferencesResponse struct {
	Version     int64                    `json:"version"`
	Preferences []MenuPreferenceResponse `json:"preferences"`
}

// SaveMenuPreferencesResponse 保存成功响应：返回新版本号与请求追踪 ID。
type SaveMenuPreferencesResponse struct {
	Version   int64  `json:"version"`
	RequestID string `json:"request_id"`
}

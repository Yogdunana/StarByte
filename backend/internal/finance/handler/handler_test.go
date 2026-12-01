package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/finance/dto"
	financeService "github.com/Yogdunana/StarByte/backend/internal/finance/service"
	rbacModel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/pkg/middleware/auth"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubService struct {
	lastReq    *dto.ListRecordRequest
	lastFormat string
	data       []byte
	filename   string
	err        error
}

var _ financeService.Service = (*stubService)(nil)

func (s *stubService) Create(context.Context, uuid.UUID, *dto.CreateRecordRequest, *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	return nil, nil
}

func (s *stubService) Update(context.Context, uuid.UUID, uuid.UUID, *dto.UpdateRecordRequest, *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	return nil, nil
}

func (s *stubService) Delete(context.Context, uuid.UUID, uuid.UUID, *rbacModel.DataScopeCondition) error {
	return nil
}

func (s *stubService) Get(context.Context, uuid.UUID, uuid.UUID, *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	return nil, nil
}

func (s *stubService) List(context.Context, uuid.UUID, *dto.ListRecordRequest, *rbacModel.DataScopeCondition) ([]*dto.RecordResponse, int64, int, int, error) {
	return nil, 0, 1, 20, nil
}

func (s *stubService) Export(_ context.Context, _ uuid.UUID, req *dto.ListRecordRequest, _ *rbacModel.DataScopeCondition, format string) ([]byte, string, error) {
	s.lastReq = req
	s.lastFormat = format
	return s.data, s.filename, s.err
}

func (s *stubService) Categories(context.Context) ([]dto.CategoryResponse, error) {
	return nil, nil
}

func (s *stubService) Summary(context.Context, uuid.UUID, dto.SummaryQuery, *rbacModel.DataScopeCondition) (*dto.SummaryResponse, error) {
	return nil, nil
}

func newExportContext(query string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/finance/export"+query, nil)
	c.Set(auth.ContextKeyUserID, uuid.NewString())
	return c, w
}

func TestExportStreamsAttachmentWithListFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubService{data: []byte("PK\x03\x04"), filename: "finance_records.xlsx"}
	h := New(stub)
	c, w := newExportContext("?format=excel&keyword=%E4%BC%9A%E8%B4%B9&direction=2")

	h.Export(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "attachment; filename=\"finance_records.xlsx\"", w.Header().Get("Content-Disposition"))
	assert.Equal(t, []byte("PK\x03\x04"), w.Body.Bytes())
	require.NotNil(t, stub.lastReq)
	assert.Equal(t, "会费", stub.lastReq.Keyword)
	require.NotNil(t, stub.lastReq.Direction)
	assert.Equal(t, int16(2), *stub.lastReq.Direction)
	assert.Equal(t, "excel", stub.lastFormat)
}

func TestExportDefaultsToExcelAndSurfacesErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubService{err: response.NewError(response.CodeExportEmptyData, "暂无可导出的财务记录")}
	h := New(stub)
	c, w := newExportContext("")

	h.Export(c)

	assert.NotEqual(t, http.StatusNotImplemented, w.Code)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "excel", stub.lastFormat)
	assert.Empty(t, w.Header().Get("Content-Disposition"))
}

package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	exportDTO "github.com/Yogdunana/StarByte/backend/internal/export/dto"
	exportService "github.com/Yogdunana/StarByte/backend/internal/export/service"
	"github.com/Yogdunana/StarByte/backend/internal/finance/dto"
	"github.com/Yogdunana/StarByte/backend/internal/finance/model"
	"github.com/Yogdunana/StarByte/backend/internal/finance/repo"
	rbacModel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/google/uuid"
)

// exportRowLimit 与列表共用筛选，导出最多取 10000 行，避免一次拉爆内存。
const exportRowLimit = 10000

type Service interface {
	Create(ctx context.Context, operator uuid.UUID, req *dto.CreateRecordRequest, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error)
	Update(ctx context.Context, operator, id uuid.UUID, req *dto.UpdateRecordRequest, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error)
	Delete(ctx context.Context, operator, id uuid.UUID, scope *rbacModel.DataScopeCondition) error
	Get(ctx context.Context, viewer, id uuid.UUID, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error)
	List(ctx context.Context, viewer uuid.UUID, req *dto.ListRecordRequest, scope *rbacModel.DataScopeCondition) ([]*dto.RecordResponse, int64, int, int, error)
	Export(ctx context.Context, viewer uuid.UUID, req *dto.ListRecordRequest, scope *rbacModel.DataScopeCondition, format string) ([]byte, string, error)
	Categories(ctx context.Context) ([]dto.CategoryResponse, error)
	Summary(ctx context.Context, viewer uuid.UUID, q dto.SummaryQuery, scope *rbacModel.DataScopeCondition) (*dto.SummaryResponse, error)
}

type financeService struct{ rows repo.Repository }

func New(rows repo.Repository) Service { return &financeService{rows: rows} }

func (s *financeService) Create(ctx context.Context, operator uuid.UUID, req *dto.CreateRecordRequest, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	if req.Amount <= 0 {
		return nil, response.NewError(response.CodeFinanceInvalidAmount, "金额必须大于 0")
	}
	catID, err := uuid.Parse(req.CategoryID)
	if err != nil {
		return nil, response.NewError(response.CodeBadRequest, "分类 ID 无效")
	}
	cat, err := s.rows.GetCategory(ctx, catID)
	if err != nil {
		return nil, fmt.Errorf("get category: %w", err)
	}
	if cat == nil {
		return nil, response.NewError(response.CodeFinanceCategoryGone, "收支分类不存在")
	}
	if err := matchDirection(cat, req.Direction); err != nil {
		return nil, err
	}
	now := time.Now()
	row := &model.Record{
		ID: uuid.New(), CategoryID: catID, Amount: req.Amount, Direction: cat.Direction,
		OccurredAt: dateOnly(req.OccurredAt), Title: strings.TrimSpace(req.Title),
		Remark: req.Remark, CreatedBy: &operator, CreatedAt: now,
	}
	if req.DepartmentID != "" {
		dept, err := parseDepartmentID(req.DepartmentID)
		if err != nil {
			return nil, err
		}
		if !canAssignDepartment(scope, dept, operator) {
			return nil, response.NewError(response.CodeFinanceNoAccess, "无权为该部门登记财务记录")
		}
		row.DepartmentID = dept
	}
	if err := s.rows.Create(ctx, row); err != nil {
		return nil, fmt.Errorf("create finance record: %w", err)
	}
	return s.Get(ctx, operator, row.ID, nil)
}

func (s *financeService) Update(ctx context.Context, operator, id uuid.UUID, req *dto.UpdateRecordRequest, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	row, err := s.must(ctx, operator, id, scope)
	if err != nil {
		return nil, err
	}
	if req.Amount != nil {
		if *req.Amount <= 0 {
			return nil, response.NewError(response.CodeFinanceInvalidAmount, "金额必须大于 0")
		}
		row.Amount = *req.Amount
	}
	if req.CategoryID != nil {
		catID, err := uuid.Parse(*req.CategoryID)
		if err != nil {
			return nil, response.NewError(response.CodeBadRequest, "分类 ID 无效")
		}
		row.CategoryID = catID
	}
	if req.CategoryID != nil || req.Direction != nil {
		cat, err := s.rows.GetCategory(ctx, row.CategoryID)
		if err != nil {
			return nil, fmt.Errorf("get category: %w", err)
		}
		if cat == nil {
			return nil, response.NewError(response.CodeFinanceCategoryGone, "收支分类不存在")
		}
		if req.Direction != nil {
			if err := matchDirection(cat, *req.Direction); err != nil {
				return nil, err
			}
		}
		row.Direction = cat.Direction
	}
	if req.OccurredAt != nil {
		row.OccurredAt = dateOnly(*req.OccurredAt)
	}
	if req.Title != nil {
		row.Title = strings.TrimSpace(*req.Title)
	}
	if req.Remark != nil {
		row.Remark = *req.Remark
	}
	if req.DepartmentID != nil {
		dept, err := parseDepartmentID(*req.DepartmentID)
		if err != nil {
			return nil, err
		}
		if dept == nil {
			if !canClearDepartment(scope, operator) {
				return nil, response.NewError(response.CodeFinanceNoAccess, "无权清空该记录的部门")
			}
		} else if !canAssignDepartment(scope, dept, operator) {
			return nil, response.NewError(response.CodeFinanceNoAccess, "无权为该部门登记财务记录")
		}
		row.DepartmentID = dept
	}
	if err := s.rows.Update(ctx, row); err != nil {
		return nil, fmt.Errorf("update finance record: %w", err)
	}
	return s.Get(ctx, operator, id, nil)
}

func (s *financeService) Delete(ctx context.Context, operator, id uuid.UUID, scope *rbacModel.DataScopeCondition) error {
	if _, err := s.must(ctx, operator, id, scope); err != nil {
		return err
	}
	if err := s.rows.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete finance record: %w", err)
	}
	return nil
}

func (s *financeService) Get(ctx context.Context, viewer, id uuid.UUID, scope *rbacModel.DataScopeCondition) (*dto.RecordResponse, error) {
	row, err := s.rows.GetNamed(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get finance record: %w", err)
	}
	if row == nil {
		return nil, response.NewError(response.CodeFinanceNotFound, "财务记录不存在")
	}
	if !canAccess(scope, row.CreatedBy, row.DepartmentID, viewer) {
		return nil, response.NewError(response.CodeFinanceNoAccess, "无权查看该财务记录")
	}
	return mapRecord(row), nil
}

func (s *financeService) List(ctx context.Context, viewer uuid.UUID, req *dto.ListRecordRequest, scope *rbacModel.DataScopeCondition) ([]*dto.RecordResponse, int64, int, int, error) {
	rows, total, err := s.rows.List(ctx, req, rewriteScope(scope, viewer))
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("list finance records: %w", err)
	}
	page, size := req.Page, req.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	out := make([]*dto.RecordResponse, 0, len(rows))
	for i := range rows {
		out = append(out, mapRecord(&rows[i]))
	}
	return out, total, page, size, nil
}

// Export 复用导出引擎同步渲染财务明细，筛选条件、排序与列表完全一致。
func (s *financeService) Export(ctx context.Context, viewer uuid.UUID, req *dto.ListRecordRequest, scope *rbacModel.DataScopeCondition, format string) ([]byte, string, error) {
	if req == nil {
		req = &dto.ListRecordRequest{}
	}
	rows, err := s.rows.ListForExport(ctx, req, rewriteScope(scope, viewer), exportRowLimit)
	if err != nil {
		return nil, "", fmt.Errorf("export finance records: %w", err)
	}
	if len(rows) == 0 {
		return nil, "", response.NewError(response.CodeExportEmptyData, "暂无可导出的财务记录")
	}
	tableRows := make([][]string, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		tableRows = append(tableRows, []string{
			row.OccurredAt.Format("2006-01-02"),
			row.CategoryName,
			directionLabel(row.Direction),
			strconv.FormatFloat(row.Amount, 'f', 2, 64),
			row.DepartmentName,
			row.Title,
			row.Remark,
			row.CreatorName,
		})
	}
	return exportService.RenderTable(format, &exportDTO.TableExportRequest{
		Filename: "finance_records",
		Title:    "财务收支明细",
		Columns:  []string{"日期", "分类", "收支方向", "金额", "部门", "标题", "备注", "登记人"},
		Rows:     tableRows,
		Sheet:    "财务",
	})
}

func directionLabel(direction int16) string {
	if direction == model.DirectionIncome {
		return "收入"
	}
	return "支出"
}

func (s *financeService) Categories(ctx context.Context) ([]dto.CategoryResponse, error) {
	rows, err := s.rows.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list finance categories: %w", err)
	}
	out := make([]dto.CategoryResponse, 0, len(rows))
	for _, c := range rows {
		out = append(out, dto.CategoryResponse{
			ID: c.ID.String(), Name: c.Name, Code: c.Code, Direction: c.Direction, Description: c.Description,
		})
	}
	return out, nil
}

func (s *financeService) Summary(ctx context.Context, viewer uuid.UUID, q dto.SummaryQuery, scope *rbacModel.DataScopeCondition) (*dto.SummaryResponse, error) {
	totals, cats, err := s.rows.Summary(ctx, q.From, q.To, q.CategoryID, rewriteScope(scope, viewer))
	if err != nil {
		return nil, fmt.Errorf("finance summary: %w", err)
	}
	out := &dto.SummaryResponse{ByCategory: []dto.CategorySum{}}
	for _, row := range totals {
		if row.Direction == model.DirectionIncome {
			out.IncomeTotal = row.Total
			out.IncomeCount = row.Count
		} else {
			out.ExpenseTotal = row.Total
			out.ExpenseCount = row.Count
		}
	}
	out.Balance = out.IncomeTotal - out.ExpenseTotal
	for _, c := range cats {
		out.ByCategory = append(out.ByCategory, dto.CategorySum{
			CategoryID: c.CategoryID.String(), CategoryName: c.CategoryName,
			Direction: c.Direction, Total: c.Total, Count: c.Count,
		})
	}
	return out, nil
}

func (s *financeService) must(ctx context.Context, viewer, id uuid.UUID, scope *rbacModel.DataScopeCondition) (*model.Record, error) {
	row, err := s.rows.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get finance record: %w", err)
	}
	if row == nil {
		return nil, response.NewError(response.CodeFinanceNotFound, "财务记录不存在")
	}
	if !canAccess(scope, row.CreatedBy, row.DepartmentID, viewer) {
		return nil, response.NewError(response.CodeFinanceNoAccess, "无权操作该财务记录")
	}
	return row, nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.In(asiaShanghai()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func asiaShanghai() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

func matchDirection(cat *model.Category, direction int16) error {
	if cat.Direction != direction {
		return response.NewError(response.CodeFinanceDirectionMismatch, "收支方向须与分类一致")
	}
	return nil
}

func parseDepartmentID(raw string) (*uuid.UUID, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, response.NewError(response.CodeBadRequest, "部门 ID 无效")
	}
	return &id, nil
}

func mapRecord(row *model.RecordNamed) *dto.RecordResponse {
	out := &dto.RecordResponse{
		ID: row.ID.String(), CategoryID: row.CategoryID.String(), CategoryName: row.CategoryName,
		Amount: row.Amount, Direction: row.Direction, OccurredAt: row.OccurredAt,
		Title: row.Title, Remark: row.Remark, CreatedAt: row.CreatedAt,
	}
	if row.DepartmentID != nil {
		out.DepartmentID = row.DepartmentID.String()
		out.DepartmentName = row.DepartmentName
	}
	if row.CreatedBy != nil {
		out.CreatedBy = &dto.Person{ID: row.CreatedBy.String(), Name: row.CreatorName}
	}
	return out
}

package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/finance/dto"
	"github.com/Yogdunana/StarByte/backend/internal/finance/model"
	rbacModel "github.com/Yogdunana/StarByte/backend/internal/rbac/model"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFinanceCRUDAndSummary(t *testing.T) {
	mem := newMem()
	cat := &model.Category{ID: uuid.New(), Name: "会费", Code: "dues", Direction: model.DirectionIncome}
	mem.cats[cat.ID] = cat
	svc := New(mem)
	op := uuid.New()
	ctx := context.Background()

	_, err := svc.Create(ctx, op, &dto.CreateRecordRequest{
		CategoryID: cat.ID.String(), Amount: 0, Direction: 2, OccurredAt: time.Now(), Title: "x",
	}, nil)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceInvalidAmount, err.(*response.AppError).Code)

	_, err = svc.Create(ctx, op, &dto.CreateRecordRequest{
		CategoryID: cat.ID.String(), Amount: 10, Direction: model.DirectionExpense,
		OccurredAt: time.Now(), Title: "错向",
	}, nil)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceDirectionMismatch, err.(*response.AppError).Code)

	created, err := svc.Create(ctx, op, &dto.CreateRecordRequest{
		CategoryID: cat.ID.String(), Amount: 100, Direction: model.DirectionIncome,
		OccurredAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Title: "会费",
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "会费", created.Title)

	title := "秋季会费"
	updated, err := svc.Update(ctx, op, uuid.MustParse(created.ID), &dto.UpdateRecordRequest{Title: &title}, nil)
	require.NoError(t, err)
	assert.Equal(t, title, updated.Title)

	list, total, _, _, err := svc.List(ctx, op, &dto.ListRecordRequest{}, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, list, 1)

	sum, err := svc.Summary(ctx, op, dto.SummaryQuery{}, nil)
	require.NoError(t, err)
	assert.Equal(t, 100.0, sum.IncomeTotal)
	assert.Equal(t, 100.0, sum.Balance)

	cats, err := svc.Categories(ctx)
	require.NoError(t, err)
	assert.Len(t, cats, 1)

	require.NoError(t, svc.Delete(ctx, op, uuid.MustParse(created.ID), nil))
	_, err = svc.Get(ctx, op, uuid.MustParse(created.ID), nil)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceNotFound, err.(*response.AppError).Code)
}

func TestDateOnlyUsesShanghaiCalendar(t *testing.T) {
	// 2026-09-07 00:00 GMT+8 serializes to 2026-09-06T16:00:00Z
	got := dateOnly(time.Date(2026, 9, 6, 16, 0, 0, 0, time.UTC))
	assert.Equal(t, 2026, got.Year())
	assert.Equal(t, time.September, got.Month())
	assert.Equal(t, 7, got.Day())
}

func TestFinanceSelfCannotTagForeignDept(t *testing.T) {
	mem := newMem()
	cat := &model.Category{ID: uuid.New(), Name: "会费", Code: "dues", Direction: model.DirectionIncome}
	mem.cats[cat.ID] = cat
	svc := New(mem)
	op := uuid.New()
	self := &rbacModel.DataScopeCondition{Query: "1 = 0", IsSelf: true}
	other := uuid.New()
	_, err := svc.Create(context.Background(), op, &dto.CreateRecordRequest{
		CategoryID: cat.ID.String(), Amount: 10, Direction: model.DirectionIncome,
		OccurredAt: time.Now(), Title: "会费", DepartmentID: other.String(),
	}, self)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceNoAccess, err.(*response.AppError).Code)
}

func TestFinanceExportMatchesListFilters(t *testing.T) {
	mem := newMem()
	incomeCat := &model.Category{ID: uuid.New(), Name: "会费", Code: "dues", Direction: model.DirectionIncome}
	expenseCat := &model.Category{ID: uuid.New(), Name: "场地", Code: "venue", Direction: model.DirectionExpense}
	mem.cats[incomeCat.ID] = incomeCat
	mem.cats[expenseCat.ID] = expenseCat
	op := uuid.New()
	add := func(cat *model.Category, amount float64, title string) {
		id := uuid.New()
		mem.recs[id] = &model.Record{
			ID: id, CategoryID: cat.ID, Amount: amount, Direction: cat.Direction,
			OccurredAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Title: title, CreatedBy: &op,
		}
	}
	add(incomeCat, 120.5, "秋季会费")
	add(expenseCat, 80, "场地租金")
	svc := New(mem)
	ctx := context.Background()

	direction := model.DirectionIncome
	deptID := uuid.New()
	scope := &rbacModel.DataScopeCondition{Query: "department_id = ?", Args: []interface{}{deptID}}
	data, filename, err := svc.Export(ctx, op, &dto.ListRecordRequest{Direction: &direction, Keyword: "会费"}, scope, "excel")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(data), "PK"), "xlsx 应为 zip 容器")
	assert.Equal(t, "finance_records.xlsx", filename)

	require.NotNil(t, mem.lastExportReq)
	assert.Equal(t, direction, *mem.lastExportReq.Direction)
	assert.Equal(t, "会费", mem.lastExportReq.Keyword)
	require.NotNil(t, mem.lastExportScope)
	assert.Equal(t, "r.department_id = ?", mem.lastExportScope.Query)
	assert.Equal(t, exportRowLimit, mem.lastExportLimit)

	csvData, csvName, err := svc.Export(ctx, op, &dto.ListRecordRequest{}, nil, "csv")
	require.NoError(t, err)
	assert.Equal(t, "finance_records.csv", csvName)
	assert.Contains(t, string(csvData), "日期")
	assert.Contains(t, string(csvData), "会费")
	assert.Contains(t, string(csvData), "收入")

	_, _, err = svc.Export(ctx, op, &dto.ListRecordRequest{}, nil, "xml")
	require.Error(t, err)
	assert.Equal(t, response.CodeExportInvalidFormat, err.(*response.AppError).Code)

	_, _, err = New(newMem()).Export(ctx, op, &dto.ListRecordRequest{}, nil, "excel")
	require.Error(t, err)
	assert.Equal(t, response.CodeExportEmptyData, err.(*response.AppError).Code)
}

func TestFinanceDeptScopeCannotRetagOrClear(t *testing.T) {
	mem := newMem()
	cat := &model.Category{ID: uuid.New(), Name: "会费", Code: "dues", Direction: model.DirectionIncome}
	mem.cats[cat.ID] = cat
	svc := New(mem)
	op := uuid.New()
	deptA := uuid.New()
	deptB := uuid.New()
	scope := &rbacModel.DataScopeCondition{Query: "department_id = ?", Args: []interface{}{deptA}}
	ctx := context.Background()
	created, err := svc.Create(ctx, op, &dto.CreateRecordRequest{
		CategoryID: cat.ID.String(), Amount: 10, Direction: model.DirectionIncome,
		OccurredAt: time.Now(), Title: "会费", DepartmentID: deptA.String(),
	}, scope)
	require.NoError(t, err)

	other := deptB.String()
	_, err = svc.Update(ctx, op, uuid.MustParse(created.ID), &dto.UpdateRecordRequest{DepartmentID: &other}, scope)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceNoAccess, err.(*response.AppError).Code)

	bad := "not-a-uuid"
	_, err = svc.Update(ctx, op, uuid.MustParse(created.ID), &dto.UpdateRecordRequest{DepartmentID: &bad}, scope)
	require.Error(t, err)
	assert.Equal(t, response.CodeBadRequest, err.(*response.AppError).Code)

	empty := ""
	_, err = svc.Update(ctx, op, uuid.MustParse(created.ID), &dto.UpdateRecordRequest{DepartmentID: &empty}, scope)
	require.Error(t, err)
	assert.Equal(t, response.CodeFinanceNoAccess, err.(*response.AppError).Code)
}

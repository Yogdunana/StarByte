package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"github.com/xuri/excelize/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/export/dto"
	"github.com/Yogdunana/StarByte/backend/internal/export/model"
	"github.com/Yogdunana/StarByte/backend/internal/export/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testUserID = "u1"

func newTestSvc(t *testing.T) (ExportService, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewExportService(repo.NewRedisRepo(rdb), nil, nil), mr
}

func sampleReq(rows int) *dto.TableExportRequest {
	data := make([][]string, rows)
	for i := 0; i < rows; i++ {
		data[i] = []string{"张三", "技术部"}
	}
	return &dto.TableExportRequest{
		Filename: "members",
		Title:    "会员名单",
		Columns:  []string{"姓名", "部门"},
		Rows:     data,
		Sheet:    "Sheet1",
	}
}

func TestCSV_BOMAndDelimiter(t *testing.T) {
	req := sampleReq(1)
	req.Delimiter = ";"
	raw, err := buildCSV(req)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(raw), 4)
	assert.Equal(t, []byte{0xEF, 0xBB, 0xBF}, raw[:3])
	body := string(raw[3:])
	assert.Contains(t, body, "姓名;部门")
	assert.Contains(t, body, "张三;技术部")
}

func TestExcel_ZipMagic(t *testing.T) {
	raw, err := buildExcel(sampleReq(2))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(raw), 4)
	assert.Equal(t, []byte{'P', 'K', 0x03, 0x04}, raw[:4])
}

func TestJSON_Roundtrip(t *testing.T) {
	req := sampleReq(1)
	raw, err := buildJSON(req)
	require.NoError(t, err)
	var got struct {
		Columns []string   `json:"columns"`
		Rows    [][]string `json:"rows"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, req.Columns, got.Columns)
	assert.Equal(t, req.Rows, got.Rows)
}

func TestPDF_StartsWithPercentPDF(t *testing.T) {
	raw, err := buildTablePDF(sampleReq(1))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(raw), 4)
	assert.Equal(t, "%PDF", string(raw[:4]))
}

func TestExport_EmptyRows(t *testing.T) {
	svc, _ := newTestSvc(t)
	_, err := svc.ExportTable(context.Background(), "csv", "", &dto.TableExportRequest{
		Columns: []string{"a"}, Rows: nil,
	})
	require.Error(t, err)
	assert.Equal(t, response.CodeExportEmptyData, err.(*response.AppError).Code)
}

func TestExport_InvalidFormat(t *testing.T) {
	svc, _ := newTestSvc(t)
	_, err := svc.ExportTable(context.Background(), "xml", "", sampleReq(1))
	require.Error(t, err)
	assert.Equal(t, response.CodeExportInvalidFormat, err.(*response.AppError).Code)
}

func TestExport_TemplateMissing(t *testing.T) {
	svc, _ := newTestSvc(t)
	_, err := svc.ExportTemplate(context.Background(), "no_such_tpl", "", &dto.TemplateExportRequest{})
	require.Error(t, err)
	assert.Equal(t, response.CodeExportTplNotFound, err.(*response.AppError).Code)
}

func TestExport_TaskNotFound(t *testing.T) {
	svc, _ := newTestSvc(t)
	_, err := svc.GetTask(context.Background(), "missing", testUserID, false)
	require.Error(t, err)
	assert.Equal(t, response.CodeExportTaskNotFound, err.(*response.AppError).Code)
}

func TestExport_SyncCSVAndDownload(t *testing.T) {
	svc, _ := newTestSvc(t)
	out, err := svc.ExportTable(context.Background(), "csv", testUserID, sampleReq(1))
	require.NoError(t, err)
	assert.Equal(t, model.StatusDone, out.Status)
	assert.NotEmpty(t, out.TaskID)
	assert.NotEmpty(t, out.FileID)
	dl, err := svc.Download(context.Background(), out.FileID, testUserID, false, true)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(dl.Bytes), 3)
	assert.Equal(t, []byte{0xEF, 0xBB, 0xBF}, dl.Bytes[:3])
}

func TestExport_AllFormats(t *testing.T) {
	svc, _ := newTestSvc(t)
	ctx := context.Background()
	for _, format := range []string{"excel", "csv", "pdf", "json"} {
		out, err := svc.ExportTable(ctx, format, testUserID, sampleReq(1))
		require.NoError(t, err, format)
		assert.Equal(t, model.StatusDone, out.Status, format)
		dl, err := svc.Download(ctx, out.FileID, testUserID, false, true)
		require.NoError(t, err, format)
		require.NotEmpty(t, dl.Bytes, format)
		switch format {
		case "excel":
			assert.Equal(t, []byte{'P', 'K', 0x03, 0x04}, dl.Bytes[:4])
		case "pdf":
			assert.Equal(t, "%PDF", string(dl.Bytes[:4]))
		case "json":
			assert.True(t, json.Valid(dl.Bytes))
		}
	}
}

func TestExport_BuiltinTemplates(t *testing.T) {
	svc, _ := newTestSvc(t)
	list := svc.ListTemplates()
	require.Len(t, list, 3)
	ctx := context.Background()
	for _, tpl := range list {
		out, err := svc.ExportTemplate(ctx, tpl.ID, testUserID, &dto.TemplateExportRequest{
			Filename:  tpl.ID,
			Watermark: "StarByte",
			Vars: map[string]string{
				"Title":    tpl.Name,
				"Date":     "2026-09-06",
				"RealName": "张三",
			},
		})
		require.NoError(t, err, tpl.ID)
		dl, err := svc.Download(ctx, out.FileID, testUserID, false, true)
		require.NoError(t, err, tpl.ID)
		assert.Equal(t, "%PDF", string(dl.Bytes[:4]), tpl.ID)
	}
}

func TestExport_ExpiredDownload(t *testing.T) {
	svc, mr := newTestSvc(t)
	out, err := svc.ExportTable(context.Background(), "json", testUserID, sampleReq(1))
	require.NoError(t, err)
	key := model.FileKey(out.FileID)
	raw, err := mr.Get(key)
	require.NoError(t, err)
	var meta model.FileMeta
	require.NoError(t, json.Unmarshal([]byte(raw), &meta))
	meta.ExpiresAt = time.Now().Add(-time.Minute)
	updated, err := json.Marshal(meta)
	require.NoError(t, err)
	require.NoError(t, mr.Set(key, string(updated)))
	_, err = svc.Download(context.Background(), out.FileID, testUserID, false, true)
	require.Error(t, err)
	assert.Equal(t, response.CodeExportFileExpired, err.(*response.AppError).Code)
}

func TestExport_ExpiredMissingFile(t *testing.T) {
	svc, _ := newTestSvc(t)
	_, err := svc.Download(context.Background(), "gone", testUserID, false, true)
	require.Error(t, err)
	assert.Equal(t, response.CodeExportFileExpired, err.(*response.AppError).Code)
}

func TestExport_AsyncPath(t *testing.T) {
	old := asyncRowThreshold
	asyncRowThreshold = 2
	defer func() { asyncRowThreshold = old }()

	svc, _ := newTestSvc(t)
	out, err := svc.ExportTable(context.Background(), "csv", testUserID, sampleReq(3))
	require.NoError(t, err)
	assert.Equal(t, model.StatusPending, out.Status)
	assert.NotEmpty(t, out.TaskID)
	assert.Empty(t, out.FileID)

	require.Eventually(t, func() bool {
		got, err := svc.GetTask(context.Background(), out.TaskID, testUserID, false)
		return err == nil && got.Status == model.StatusDone && got.FileID != ""
	}, 5*time.Second, 50*time.Millisecond)
}

func TestExport_TooManyRows(t *testing.T) {
	old := maxExportRows
	maxExportRows = 1
	defer func() { maxExportRows = old }()
	svc, _ := newTestSvc(t)
	_, err := svc.ExportTable(context.Background(), "csv", "", sampleReq(2))
	require.Error(t, err)
	assert.Equal(t, response.CodeExportTooManyRows, err.(*response.AppError).Code)
}

// panicRepo 在落盘文件时 panic，用来验证异步协程的 recover。
type panicRepo struct{ repo.ExportRepo }

func (p panicRepo) SaveFile(context.Context, *model.FileMeta) error { panic("boom") }

// failFileRepo 模拟存储写失败，用来验证异步错误不会被吞掉。
type failFileRepo struct{ repo.ExportRepo }

func (f failFileRepo) SaveFile(context.Context, *model.FileMeta) error {
	return errors.New("redis down")
}

func TestExport_AsyncPanicMarksFailed(t *testing.T) {
	old := asyncRowThreshold
	asyncRowThreshold = 2
	defer func() { asyncRowThreshold = old }()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := NewExportService(panicRepo{repo.NewRedisRepo(rdb)}, nil, nil)

	out, err := svc.ExportTable(context.Background(), "csv", testUserID, sampleReq(3))
	require.NoError(t, err)
	require.NotEmpty(t, out.TaskID)

	require.Eventually(t, func() bool {
		got, err := svc.GetTask(context.Background(), out.TaskID, testUserID, false)
		return err == nil && got.Status == model.StatusFailed && strings.Contains(got.Error, "异常终止")
	}, 5*time.Second, 50*time.Millisecond)
}

func TestExport_AsyncFailureMarksFailed(t *testing.T) {
	old := asyncRowThreshold
	asyncRowThreshold = 2
	defer func() { asyncRowThreshold = old }()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := NewExportService(failFileRepo{repo.NewRedisRepo(rdb)}, nil, nil)

	out, err := svc.ExportTable(context.Background(), "csv", testUserID, sampleReq(3))
	require.NoError(t, err)
	require.NotEmpty(t, out.TaskID)

	require.Eventually(t, func() bool {
		got, err := svc.GetTask(context.Background(), out.TaskID, testUserID, false)
		return err == nil && got.Status == model.StatusFailed && got.Error != ""
	}, 5*time.Second, 50*time.Millisecond)
}

func TestExport_AsyncBusyRejected(t *testing.T) {
	old := asyncRowThreshold
	asyncRowThreshold = 2
	defer func() { asyncRowThreshold = old }()

	svc, _ := newTestSvc(t)
	impl := svc.(*exportService)
	for i := 0; i < cap(impl.sem); i++ {
		impl.sem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(impl.sem); i++ {
			<-impl.sem
		}
	}()

	_, err := svc.ExportTable(context.Background(), "csv", testUserID, sampleReq(3))
	require.Error(t, err)
	assert.Equal(t, response.CodeExportBusy, err.(*response.AppError).Code)
}

func TestFilenameAndSheetHelpers(t *testing.T) {
	assert.Equal(t, "export.csv", filenameOf("", "csv"))
	assert.Equal(t, "a_b.xlsx", filenameOf("a/b", "excel"))
	assert.Equal(t, "Sheet1", sanitizeSheet(""))
	assert.Equal(t, "ok", sanitizeSheet("ok"))
}

func TestHtmlToText(t *testing.T) {
	got := parseSimpleHTML("<h1>标题</h1><p>hello<br/>world</p>")
	assert.Equal(t, []htmlLine{{kind: "h1", text: "标题"}, {kind: "p", text: "hello\nworld"}}, got)
}

func TestRenderTable_CSV(t *testing.T) {
	data, name, err := RenderTable("csv", sampleReq(1))
	require.NoError(t, err)
	assert.Equal(t, "members.csv", name)
	assert.Contains(t, string(data), "张三")
}

func TestUnicodePDFArtifact(t *testing.T) {
	req := &dto.TableExportRequest{Title: "入会申请 / Application / Заявление", Columns: []string{"姓名 / Name", "学号 / ID", "备注 / Примечание"}, Rows: [][]string{{"张三", "202600001", "Привет, мир! Ёё"}, {"李四 / Иван", "202600002", "中文 English Русский"}}}
	raw, err := buildTablePDF(req)
	require.NoError(t, err)
	if path := os.Getenv("STARBYTE_PDF_QA_OUTPUT"); path != "" {
		require.NoError(t, os.WriteFile(path, raw, 0600))
	}
}

func TestExportUnicodeRoundTrip(t *testing.T) {
	req := &dto.TableExportRequest{Columns: []string{"姓名", "Name", "Имя"}, Rows: [][]string{{"张三", "Alice", "Иван Ёё"}}}
	csvData, err := buildCSV(req)
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(csvData, []byte{0xef, 0xbb, 0xbf}))
	rows, err := csv.NewReader(bytes.NewReader(csvData[3:])).ReadAll()
	require.NoError(t, err)
	require.Equal(t, req.Rows[0], rows[1])
	excelData, err := buildExcel(req)
	require.NoError(t, err)
	book, err := excelize.OpenReader(bytes.NewReader(excelData))
	require.NoError(t, err)
	defer book.Close()
	rows, err = book.GetRows(book.GetSheetName(0))
	require.NoError(t, err)
	require.Equal(t, req.Rows[0], rows[1])
	html, err := renderTemplate("member_application", map[string]string{"Title": "申请 / Заявление", "RealName": "张三 & Иван <A>"})
	require.NoError(t, err)
	lines := parseSimpleHTML(html)
	require.Equal(t, "h1", lines[0].kind)
	require.Equal(t, "申请 / Заявление", lines[0].text)
	require.Contains(t, lines, htmlLine{kind: "p", text: "申请人: 张三 & Иван <A>"})
	raw, err := buildTemplatePDF(html, "申请 / Заявление", "")
	require.NoError(t, err)
	if path := os.Getenv("STARBYTE_PDF_QA_OUTPUT"); path != "" {
		require.NoError(t, os.WriteFile(path+".template.pdf", raw, 0600))
	}
}

func TestRussianPrintTemplateKeepsApplicantData(t *testing.T) {
	body, err := renderTemplate("member_application", map[string]string{"RealName": "张三 & Иван"}, "ru-RU")
	require.NoError(t, err)
	require.Contains(t, body, `lang="ru-RU"`)
	require.Contains(t, body, "Заявитель")
	require.Contains(t, body, "张三 &amp; Иван")
	require.NotContains(t, body, "申请人")
	raw, err := buildTemplatePDF(body, "Заявка на вступление", "StarByte", "ru-RU")
	require.NoError(t, err)
	if path := os.Getenv("STARBYTE_PDF_QA_OUTPUT"); path != "" {
		require.NoError(t, os.WriteFile(path+".ru.pdf", raw, 0600))
	}
}

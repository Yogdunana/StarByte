package service

import (
	"context"
	"testing"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/scheduler/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEngine_NoopAndRetryDead(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	eng.sleeper = func(time.Duration) {}
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }

	okTask := &model.Task{
		ID: uuid.New(), Name: "ok", Code: "ok", HandlerKey: "noop",
		Status: model.StatusActive, TimeoutSec: 5, MaxRetries: 1,
		CronExpr: "0 0 0 * * *", NextRunAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, okTask))
	eng.dispatch(*okTask, true)
	got, err := mem.GetTask(ctx, okTask.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunSuccess, got.LastStatus)

	fail := &model.Task{
		ID: uuid.New(), Name: "fail", Code: "fail", HandlerKey: "fail",
		Payload: "boom", Status: model.StatusActive, TimeoutSec: 5, MaxRetries: 1,
		NextRunAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, fail))
	eng.dispatch(*fail, true)
	got, err = mem.GetTask(ctx, fail.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunRetrying, got.LastStatus)
	assert.Equal(t, 1, got.RetryCount)

	eng.dispatch(*got, true)
	got, err = mem.GetTask(ctx, fail.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunDead, got.LastStatus)

	runs, total, err := mem.ListRuns(ctx, fail.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, runs, 2)
}

func TestEngine_SkipWhenDepsMissing(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	dep := uuid.New()
	task := &model.Task{
		ID: uuid.New(), Name: "child", Code: "child", HandlerKey: "noop",
		DependsOn: encodeDepends([]string{dep.String()}),
		Status:    model.StatusActive, TimeoutSec: 5, NextRunAt: &now,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	eng.dispatch(*task, false)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Empty(t, got.LastStatus)
	require.NotNil(t, got.NextRunAt)
	assert.True(t, got.NextRunAt.After(now))
}

func TestEngine_UnknownHandlerDefers(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	task := &model.Task{
		ID: uuid.New(), Name: "gone", Code: "gone", HandlerKey: "missing",
		Status: model.StatusActive, TimeoutSec: 5, NextRunAt: &now,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	eng.dispatch(*task, false)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Empty(t, got.LastStatus)
	require.NotNil(t, got.NextRunAt)
	assert.True(t, got.NextRunAt.After(now))
}

func TestEngine_ManualSkipKeepsSchedule(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	later := now.Add(time.Hour)
	dep := uuid.New()
	task := &model.Task{
		ID: uuid.New(), Name: "child", Code: "child", HandlerKey: "noop",
		DependsOn: encodeDepends([]string{dep.String()}),
		Status:    model.StatusActive, TimeoutSec: 5, NextRunAt: &later,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	eng.dispatch(*task, true)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, got.NextRunAt)
	assert.True(t, got.NextRunAt.Equal(later))
}

func TestEngine_SuccessDoesNotRevivePaused(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	task := &model.Task{
		ID: uuid.New(), Name: "ok", Code: "ok", HandlerKey: "noop",
		Status: model.StatusActive, TimeoutSec: 5, MaxRetries: 1,
		CronExpr: "0 0 0 * * *", NextRunAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	stale := *task
	run := &model.Run{ID: uuid.New(), TaskID: task.ID, Status: model.RunRunning}
	require.NoError(t, mem.CreateRun(ctx, run))
	paused := *task
	paused.Status = model.StatusPaused
	paused.NextRunAt = nil
	require.NoError(t, mem.UpdateTask(ctx, &paused))
	eng.onSuccess(ctx, &stale, run)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusPaused, got.Status)
	assert.Nil(t, got.NextRunAt)
	assert.Equal(t, model.RunSuccess, got.LastStatus)
}

func TestEngine_PausedOneShotFinishes(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	runAt := now.Add(-time.Minute)
	task := &model.Task{
		ID: uuid.New(), Name: "once", Code: "once", HandlerKey: "noop",
		Status: model.StatusActive, TimeoutSec: 5, RunAt: &runAt, NextRunAt: &runAt,
		CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	stale := *task
	run := &model.Run{ID: uuid.New(), TaskID: task.ID, Status: model.RunRunning}
	require.NoError(t, mem.CreateRun(ctx, run))
	paused := *task
	paused.Status = model.StatusPaused
	paused.NextRunAt = nil
	require.NoError(t, mem.UpdateTask(ctx, &paused))
	eng.onSuccess(ctx, &stale, run)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.StatusFinished, got.Status)
	assert.Nil(t, got.NextRunAt)
	assert.Equal(t, model.RunSuccess, got.LastStatus)
}

func TestEngine_WorkerIDUnique(t *testing.T) {
	a := NewEngine(newMemRepo(), nil, nil)
	b := NewEngine(newMemRepo(), nil, nil)
	assert.NotEmpty(t, a.workerID)
	assert.NotEqual(t, a.workerID, b.workerID)
}

func TestLockName(t *testing.T) {
	assert.Equal(t, "scheduler:task:abc", lockName("abc", ""))
	assert.Equal(t, "scheduler:shard:east", lockName("abc", "east"))
}

// 旧用例断言"超时后仍等 handler 返回"，等于把缺陷当成预期；改为验证超时立即返回。
func TestRunWithTimeoutDoesNotWaitHandler(t *testing.T) {
	start := time.Now()
	err := runWithTimeout(context.Background(), 20*time.Millisecond, func(c context.Context) error {
		<-c.Done()
		time.Sleep(300 * time.Millisecond)
		return nil
	})
	assert.ErrorIs(t, err, ErrRunTimeout)
	assert.Less(t, time.Since(start), 200*time.Millisecond, "超时后不应等待 handler 返回")
}

func TestRunWithTimeoutRecoversPanic(t *testing.T) {
	err := runWithTimeout(context.Background(), time.Second, func(_ context.Context) error {
		panic("boom")
	})
	assert.ErrorIs(t, err, ErrRunPanic)
}

func TestEngine_TimeoutLandsTerminalState(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	RegisterHandler("blocking_timeout_test", "阻塞任务（超时用例）", func(c context.Context, _ string, _ func(string)) error {
		<-c.Done()
		return c.Err()
	})
	task := &model.Task{
		ID: uuid.New(), Name: "slow", Code: "slow", HandlerKey: "blocking_timeout_test",
		Status: model.StatusActive, TimeoutSec: 1, MaxRetries: 3, RetryCount: 2,
		CronExpr: "0 0 0 * * *", NextRunAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, task))
	eng.dispatch(*task, true)
	got, err := mem.GetTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunTimeout, got.LastStatus)
	// 终态失败要清空连续重试计数，否则下一次 run 的 Attempt 会被历史计数污染。
	assert.Equal(t, 0, got.RetryCount)
	assert.NotNil(t, got.NextRunAt)

	runs, total, err := mem.ListRuns(ctx, task.ID, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, model.RunTimeout, runs[0].Status)
	assert.Contains(t, runs[0].ErrorText, "超时")
}

func TestEngine_PanicDoesNotKillEngine(t *testing.T) {
	mem := newMemRepo()
	eng := NewEngine(mem, nil, nil)
	ctx := context.Background()
	now := time.Now()
	eng.now = func() time.Time { return now }
	RegisterHandler("panic_test", "panic 任务（恢复用例）", func(_ context.Context, _ string, _ func(string)) error {
		panic("boom")
	})
	bad := &model.Task{
		ID: uuid.New(), Name: "panic", Code: "panic", HandlerKey: "panic_test",
		Status: model.StatusActive, TimeoutSec: 5, MaxRetries: 1, NextRunAt: &now,
		CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, bad))
	eng.dispatch(*bad, true)
	got, err := mem.GetTask(ctx, bad.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunDead, got.LastStatus)

	// panic 之后引擎仍能正常执行其它任务
	ok := &model.Task{
		ID: uuid.New(), Name: "ok", Code: "ok_after_panic", HandlerKey: "noop",
		Status: model.StatusActive, TimeoutSec: 5, CronExpr: "0 0 0 * * *", NextRunAt: &now,
		CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, mem.CreateTask(ctx, ok))
	eng.dispatch(*ok, true)
	got, err = mem.GetTask(ctx, ok.ID)
	require.NoError(t, err)
	assert.Equal(t, model.RunSuccess, got.LastStatus)
}

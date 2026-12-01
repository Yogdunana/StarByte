package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Yogdunana/StarByte/backend/internal/activity/dto"
	"github.com/Yogdunana/StarByte/backend/internal/activity/model"
	"github.com/Yogdunana/StarByte/backend/internal/activity/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/google/uuid"
)

func TestRegister_AutoApprove(t *testing.T) {
	svc, _, rr, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 2)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	reg, err := svc.Register(context.Background(), activityID, user)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if reg.Status != int16(model.RegApproved) {
		t.Errorf("status = %d, want approved(%d)", reg.Status, model.RegApproved)
	}
	if len(nn.sent) == 0 || nn.sent[0] != tplActivityRegistered {
		t.Errorf("notify template = %v, want %s", nn.sent, tplActivityRegistered)
	}
	if rr.createCount != 1 {
		t.Errorf("createCount = %d, want 1", rr.createCount)
	}
	if rr.updateCount != 0 {
		t.Errorf("first-time register must Create, updateCount = %d", rr.updateCount)
	}
}

func TestRegister_Waitlist(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 1)
	activityID, _ := uuid.Parse(resp.ID)

	user1 := uuid.New()
	user2 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatalf("register user1: %v", err)
	}
	reg2, err := svc.Register(context.Background(), activityID, user2)
	if err != nil {
		t.Fatalf("register user2: %v", err)
	}
	if reg2.Status != int16(model.RegWaitlist) {
		t.Errorf("user2 status = %d, want waitlist(%d)", reg2.Status, model.RegWaitlist)
	}
}

func TestRegister_Duplicate(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Register(context.Background(), activityID, user)
	if err == nil {
		t.Fatal("expected duplicate error")
	}
	if appErr, ok := err.(*response.AppError); ok && appErr.Code != response.CodeRegistrationExists {
		t.Errorf("code = %d, want %d", appErr.Code, response.CodeRegistrationExists)
	}
}

func TestRegister_CancelledThenCreateNotUsed(t *testing.T) {
	svc, _, rr, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	if err := svc.CancelRegistration(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	creates := rr.createCount
	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatalf("re-register: %v", err)
	}
	if rr.createCount != creates {
		t.Errorf("re-register after cancel should Update, createCount %d -> %d", creates, rr.createCount)
	}
	if rr.updateCount < 2 { // cancel + re-register
		t.Errorf("updateCount = %d, want >= 2", rr.updateCount)
	}
	mine, err := svc.GetMyRegistration(context.Background(), activityID, user)
	if err != nil || mine == nil {
		t.Fatalf("GetMyRegistration: %v %v", mine, err)
	}
	if mine.Status != model.RegApproved {
		t.Errorf("status = %d, want approved", mine.Status)
	}
}

func TestRegister_WrongStatus(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)

	if _, err := svc.StartActivity(context.Background(), activityID); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Register(context.Background(), activityID, uuid.New())
	if err == nil {
		t.Fatal("expected error registering ongoing activity")
	}
	if appErr, ok := err.(*response.AppError); ok && appErr.Code != response.CodeActivityInvalidState {
		t.Errorf("code = %d, want %d", appErr.Code, response.CodeActivityInvalidState)
	}
}

func TestCancelRegistration_AutoPromote(t *testing.T) {
	svc, _, _, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 1)
	activityID, _ := uuid.Parse(resp.ID)
	user1 := uuid.New()
	user2 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user2); err != nil {
		t.Fatal(err)
	}

	if err := svc.CancelRegistration(context.Background(), activityID, user1); err != nil {
		t.Fatalf("CancelRegistration: %v", err)
	}

	reg2, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user2)
	if err != nil {
		t.Fatal(err)
	}
	if reg2 == nil || reg2.Status != model.RegApproved {
		t.Errorf("user2 status = %v, want approved", reg2)
	}

	found := false
	for i, tpl := range nn.sent {
		if tpl == tplActivityApproved {
			for _, u := range nn.targets[i] {
				if u == user2 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("user2 should receive approved notification")
	}
}

func TestCancelRegistration_NoPromoteWhenEnded(t *testing.T) {
	svc, _, _, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 1)
	activityID, _ := uuid.Parse(resp.ID)
	user1 := uuid.New()
	user2 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartActivity(context.Background(), activityID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EndActivity(context.Background(), activityID); err != nil {
		t.Fatal(err)
	}

	if err := svc.CancelRegistration(context.Background(), activityID, user1); err != nil {
		t.Fatalf("CancelRegistration: %v", err)
	}
	reg2, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user2)
	if err != nil {
		t.Fatal(err)
	}
	if reg2 == nil || reg2.Status != model.RegWaitlist {
		t.Errorf("ended activity should not promote waitlist, got %+v", reg2)
	}
	for _, tpl := range nn.sent {
		if tpl == tplActivityApproved {
			t.Error("should not notify waitlist after activity ended")
		}
	}
}

func TestCancelRegistration_NoPromoteWhenOverCapacity(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 2)
	activityID, _ := uuid.Parse(resp.ID)
	user1 := uuid.New()
	user2 := uuid.New()
	user3 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user3); err != nil {
		t.Fatal(err)
	}
	newMax := 1
	if _, err := svc.UpdateActivity(context.Background(), activityID, &dto.UpdateActivityRequest{
		MaxParticipants: &newMax,
	}); err != nil {
		t.Fatal(err)
	}

	if err := svc.CancelRegistration(context.Background(), activityID, user1); err != nil {
		t.Fatalf("CancelRegistration: %v", err)
	}
	reg3, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user3)
	if err != nil {
		t.Fatal(err)
	}
	if reg3 == nil || reg3.Status != model.RegWaitlist {
		t.Errorf("over-capacity cancel should not promote, got %+v", reg3)
	}
}

func TestApproveRegistration_RejectPromotesWaitlist(t *testing.T) {
	svc, _, _, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 1)
	activityID, _ := uuid.Parse(resp.ID)
	user1 := uuid.New()
	user2 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user2); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.ApproveRegistration(context.Background(), activityID, user1, false, "不合适"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	reg2, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user2)
	if err != nil {
		t.Fatal(err)
	}
	if reg2 == nil || reg2.Status != model.RegApproved {
		t.Errorf("rejecting approved should promote waitlist, got %+v", reg2)
	}

	foundReject, foundPromote := false, false
	for i, tpl := range nn.sent {
		if tpl == tplActivityRejected {
			for _, u := range nn.targets[i] {
				if u == user1 {
					foundReject = true
				}
			}
		}
		if tpl == tplActivityApproved {
			for _, u := range nn.targets[i] {
				if u == user2 {
					foundPromote = true
				}
			}
		}
	}
	if !foundReject {
		t.Error("rejected user should be notified")
	}
	if !foundPromote {
		t.Error("promoted waitlist user should be notified")
	}
}

func TestApproveRegistration(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	rejected := uuid.New()
	pending := uuid.New()

	for _, u := range []uuid.UUID{rejected, pending} {
		if _, err := svc.Register(context.Background(), activityID, u); err != nil {
			t.Fatal(err)
		}
	}

	regRej, err := svc.ApproveRegistration(context.Background(), activityID, rejected, false, "不合适")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if regRej.Status != int16(model.RegRejected) {
		t.Errorf("status = %d, want rejected", regRej.Status)
	}

	// 报名自动通过，这里手工置为待审批以覆盖「待审批 → 通过」分支。
	regPending, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, pending)
	if err != nil {
		t.Fatal(err)
	}
	regPending.Status = model.RegPending
	if err := svc.regs.Update(context.Background(), regPending); err != nil {
		t.Fatal(err)
	}

	regApp, err := svc.ApproveRegistration(context.Background(), activityID, pending, true, "")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if regApp.Status != int16(model.RegApproved) {
		t.Errorf("status = %d, want approved", regApp.Status)
	}
}

func TestApproveTransitionTable(t *testing.T) {
	cases := []struct {
		from, to int16
		want     bool
	}{
		{model.RegPending, model.RegApproved, true},
		{model.RegPending, model.RegRejected, true},
		{model.RegWaitlist, model.RegApproved, true},
		{model.RegWaitlist, model.RegRejected, true},
		{model.RegApproved, model.RegRejected, true},
		{model.RegApproved, model.RegApproved, false},
		{model.RegRejected, model.RegApproved, false},
		{model.RegRejected, model.RegRejected, false},
		{model.RegCancelled, model.RegApproved, false},
		{model.RegCancelled, model.RegRejected, false},
	}
	for _, c := range cases {
		if got := canApprove(c.from, c.to); got != c.want {
			t.Errorf("canApprove(%d, %d) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestApproveRegistration_RejectedCannotApprove(t *testing.T) {
	svc, _, _, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveRegistration(context.Background(), activityID, user, false, "不合适"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	sent := len(nn.sent)

	_, err := svc.ApproveRegistration(context.Background(), activityID, user, true, "")
	assertConflict(t, err)
	if len(nn.sent) != sent {
		t.Errorf("conflict approval must not notify, sent %d -> %d", sent, len(nn.sent))
	}
	reg, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user)
	if err != nil {
		t.Fatal(err)
	}
	if reg == nil || reg.Status != model.RegRejected {
		t.Errorf("status = %v, want rejected", reg)
	}
}

func TestApproveRegistration_CancelledCannotApprove(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	if err := svc.CancelRegistration(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}

	_, err := svc.ApproveRegistration(context.Background(), activityID, user, true, "")
	assertConflict(t, err)
	reg, err := svc.regs.GetByActivityAndUser(context.Background(), activityID, user)
	if err != nil {
		t.Fatal(err)
	}
	if reg == nil || reg.Status != model.RegCancelled {
		t.Errorf("status = %v, want cancelled", reg)
	}
}

func TestApproveRegistration_DuplicateApproveConflict(t *testing.T) {
	svc, _, _, _, nn := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}
	sent := len(nn.sent)

	_, err := svc.ApproveRegistration(context.Background(), activityID, user, true, "")
	assertConflict(t, err)
	if len(nn.sent) != sent {
		t.Errorf("duplicate approval must not notify, sent %d -> %d", sent, len(nn.sent))
	}
}

// staleReadRegs 模拟「读取后目标行被并发修改」：ForUpdate 返回伪造的旧状态。
type staleReadRegs struct {
	repo.RegistrationRepo
	staleStatus int16
}

func (s *staleReadRegs) GetByActivityAndUserForUpdate(ctx context.Context, activityID, userID uuid.UUID) (*model.ActivityRegistration, error) {
	reg, err := s.RegistrationRepo.GetByActivityAndUserForUpdate(ctx, activityID, userID)
	if err != nil || reg == nil {
		return reg, err
	}
	reg.Status = s.staleStatus
	return reg, nil
}

func TestApproveRegistration_ConcurrentStatusChange(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	user := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user); err != nil {
		t.Fatal(err)
	}

	// 读到待审批，但落库前该行已被并发改成已通过：条件更新影响 0 行，必须返回 409。
	stored := svc.regs
	svc.regs = &staleReadRegs{RegistrationRepo: stored, staleStatus: model.RegPending}

	_, err := svc.ApproveRegistration(context.Background(), activityID, user, true, "")
	assertConflict(t, err)

	reg, err := stored.GetByActivityAndUser(context.Background(), activityID, user)
	if err != nil {
		t.Fatal(err)
	}
	if reg == nil || reg.Status != model.RegApproved {
		t.Errorf("status = %v, want approved (unchanged)", reg)
	}
}

func assertConflict(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected 409 conflict, got nil error")
	}
	var appErr *response.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %T (%v), want *response.AppError", err, err)
	}
	if appErr.Code != response.CodeConflict {
		t.Errorf("code = %d, want %d", appErr.Code, response.CodeConflict)
	}
	if appErr.HTTPStatus != http.StatusConflict {
		t.Errorf("http status = %d, want %d", appErr.HTTPStatus, http.StatusConflict)
	}
}

func TestApproveRegistration_Full(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 1)
	activityID, _ := uuid.Parse(resp.ID)
	user1 := uuid.New()
	user2 := uuid.New()

	if _, err := svc.Register(context.Background(), activityID, user1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(context.Background(), activityID, user2); err != nil {
		t.Fatal(err)
	}
	reg2, _ := svc.regs.GetByActivityAndUser(context.Background(), activityID, user2)
	reg2.Status = model.RegPending
	_ = svc.regs.Update(context.Background(), reg2)

	_, err := svc.ApproveRegistration(context.Background(), activityID, user2, true, "")
	if err == nil {
		t.Fatal("expected full error")
	}
	if appErr, ok := err.(*response.AppError); ok && appErr.Code != response.CodeActivityFull {
		t.Errorf("code = %d, want %d", appErr.Code, response.CodeActivityFull)
	}
}

func TestListRegistrations(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)

	for i := 0; i < 3; i++ {
		if _, err := svc.Register(context.Background(), activityID, uuid.New()); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.ListRegistrations(context.Background(), activityID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Errorf("list len = %d, want 3", len(list))
	}
}

func TestGetMyRegistration_None(t *testing.T) {
	svc, _, _, _, _ := newTestSvc()
	resp := mustActivity(t, svc, uuid.New(), 10)
	activityID, _ := uuid.Parse(resp.ID)
	mine, err := svc.GetMyRegistration(context.Background(), activityID, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if mine != nil {
		t.Errorf("expected nil registration, got %+v", mine)
	}
}

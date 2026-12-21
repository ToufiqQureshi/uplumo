package support

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
)

// replyMailer records every reply email.
type replyMailer struct {
	mu   sync.Mutex
	err  error
	sent []sentMail
}

type sentMail struct {
	to, template string
	vars         map[string]string
}

func (m *replyMailer) SendTransactional(_ context.Context, to, template string, vars map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to, template, vars})
	return m.err
}

func key(t *testing.T) string {
	t.Helper()
	k, err := ids.New()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func staffUser(t *testing.T, s *Service, name string) auth.User {
	t.Helper()
	u := seed(t, s.DB)
	if _, err := s.DB.Exec(t.Context(), `UPDATE "user" SET name=$2 WHERE id=$1`, u.ID, name); err != nil {
		t.Fatal(err)
	}
	return u
}

// Owner, 19 Dec 2026: staff answer from the staff console, the email goes
// from support@uplumo.com signed with the staff member's name and Team Uplumo.
func TestStaffReplyIsSavedOnceAndEmailedToTheCustomer(t *testing.T) {
	db := pool(t)
	ctx := t.Context()
	m := &replyMailer{}
	s := &Service{DB: db, Mailer: m, ReplyTemplateID: "reply-template"}
	customer := seed(t, db)
	in := input(t)
	in.Description = strings.Repeat("My credits look wrong after the upgrade. ", 4)
	ticket, err := s.Create(ctx, customer, in)
	if err != nil {
		t.Fatal(err)
	}
	staff := staffUser(t, s, "Rahul")
	reply := ReplyInput{Body: "Hi,\n\nWe fixed your credits.", IdempotencyKey: key(t)}
	// A double click: two requests with one key save one reply.
	var wg sync.WaitGroup
	got := make([]Reply, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); got[i], errs[i] = s.AddReply(ctx, staff, ticket, reply) }()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got[0].ID != got[1].ID || got[0].StaffName != "Rahul" {
		t.Fatalf("replies = %+v", got)
	}
	if n, err := s.SendPendingReplies(ctx); err != nil || n != 1 {
		t.Fatalf("send: %d %v", n, err)
	}
	if n, err := s.SendPendingReplies(ctx); err != nil || n != 0 {
		t.Fatalf("resent: %d %v", n, err)
	}
	if len(m.sent) != 1 {
		t.Fatalf("emails = %d, want 1", len(m.sent))
	}
	mail := m.sent[0]
	if mail.to != customer.Email || mail.template != "reply-template" || mail.vars["staffName"] != "Rahul" ||
		mail.vars["body"] != reply.Body || mail.vars["ticketId"] != ticket || mail.vars["originalMessage"] != strings.TrimSpace(in.Description) {
		t.Fatalf("mail = %+v", mail)
	}
	if subj := mail.vars["subject"]; !strings.HasSuffix(subj, "…") || len([]rune(subj)) != subjectRunes+1 || strings.Contains(subj, "\n") {
		t.Fatalf("subject = %q", subj)
	}
	for k, v := range mail.vars {
		if strings.TrimSpace(v) == "" {
			t.Errorf("variable %s is empty: Loops rejects the send", k)
		}
	}
	// The same key with other text is a conflict, never a second email.
	if _, err := s.AddReply(ctx, staff, ticket, ReplyInput{Body: "Other text", IdempotencyKey: reply.IdempotencyKey}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed retry: %v", err)
	}
	reports, err := s.Recent(ctx, timeNow())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reports {
		if r.ID == ticket {
			if r.Status != "open" || len(r.Replies) != 1 || r.Replies[0].SentAt == nil || r.Replies[0].StaffEmail != staff.Email {
				t.Fatalf("report = %+v", r)
			}
			return
		}
	}
	t.Fatal("report missing from the staff list")
}

func TestReplySignatureAndClosedReports(t *testing.T) {
	db := pool(t)
	ctx := t.Context()
	m := &replyMailer{err: errors.New("loops down")}
	s := &Service{DB: db, Mailer: m, ReplyTemplateID: "reply-template"}
	customer := seed(t, db)
	ticket, err := s.Create(ctx, customer, input(t))
	if err != nil {
		t.Fatal(err)
	}
	nameless := staffUser(t, s, "  ")
	r, err := s.AddReply(ctx, nameless, ticket, ReplyInput{Body: "Looking into it.", IdempotencyKey: key(t)})
	if err != nil || r.StaffName != fallbackStaffName {
		t.Fatalf("nameless staff: %+v %v", r, err)
	}
	// A failed send keeps the reply and waits before trying again.
	if _, err := s.SendPendingReplies(ctx); err == nil {
		t.Fatal("send failure not returned")
	}
	if _, err := s.SendPendingReplies(ctx); err != nil || len(m.sent) != 1 {
		t.Fatalf("backoff not respected: %d %v", len(m.sent), err)
	}
	for _, bad := range []ReplyInput{{Body: " ", IdempotencyKey: key(t)}, {Body: "ok", IdempotencyKey: "not-a-uuid"}, {Body: strings.Repeat("x", maxReplyRunes+1), IdempotencyKey: key(t)}} {
		if _, err := s.AddReply(ctx, nameless, ticket, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid reply %q accepted: %v", bad.IdempotencyKey, err)
		}
	}
	if err := s.SetStatus(ctx, nameless, ticket, "closed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddReply(ctx, nameless, ticket, ReplyInput{Body: "Late reply", IdempotencyKey: key(t)}); !errors.Is(err, ErrClosed) {
		t.Fatalf("reply to closed report: %v", err)
	}
	if err := s.SetStatus(ctx, nameless, ticket, "open"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddReply(ctx, nameless, ticket, ReplyInput{Body: "Reopened", IdempotencyKey: key(t)}); err != nil {
		t.Fatalf("reply after reopening: %v", err)
	}
	if err := s.SetStatus(ctx, nameless, ticket, "archived"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown status: %v", err)
	}
	if err := s.SetStatus(ctx, nameless, "missing", "closed"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing report: %v", err)
	}
}

func TestOnlyStaffUseTheDesk(t *testing.T) {
	db := pool(t)
	ctx := t.Context()
	s := &Service{DB: db}
	customer := seed(t, db)
	ticket, err := s.Create(ctx, customer, input(t))
	if err != nil {
		t.Fatal(err)
	}
	staff := staffUser(t, s, "Asha")
	isStaff := func(_ context.Context, u auth.User) (bool, error) { return u.ID == staff.ID, nil }
	mux := http.NewServeMux()
	Mount(mux, Deps{Service: s, IsStaff: isStaff, WithSession: func(h http.Handler) http.Handler { return h }})
	post := func(u auth.User, path, body string) *httptest.ResponseRecorder {
		reqCtx := ctx
		if u.ID != "" {
			reqCtx = auth.WithUser(ctx, u)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(reqCtx, "POST", path, strings.NewReader(body)))
		return w
	}
	reply := `{"body":"Thanks for writing.","idempotencyKey":"` + key(t) + `"}`
	for name, u := range map[string]auth.User{"signed out": {}, "customer": customer} {
		if w := post(u, "/api/v1/staff/support/"+ticket+"/replies", reply); w.Code != 404 {
			t.Errorf("%s reply: %d", name, w.Code)
		}
		if w := post(u, "/api/v1/staff/support/"+ticket+"/status", `{"status":"closed"}`); w.Code != 404 {
			t.Errorf("%s status: %d", name, w.Code)
		}
	}
	w := post(staff, "/api/v1/staff/support/"+ticket+"/replies", reply)
	var saved Reply
	if w.Code != 201 || json.NewDecoder(w.Body).Decode(&saved) != nil || saved.StaffName != "Asha" {
		t.Fatalf("staff reply: %d %+v", w.Code, saved)
	}
	if w := post(staff, "/api/v1/staff/support/"+ticket+"/status", `{"status":"closed"}`); w.Code != 200 {
		t.Fatalf("close: %d %s", w.Code, w.Body.String())
	}
	if w := post(staff, "/api/v1/staff/support/"+ticket+"/replies", `{"body":"x","idempotencyKey":"`+key(t)+`"}`); w.Code != 409 {
		t.Fatalf("reply to closed: %d", w.Code)
	}
	if w := post(staff, "/api/v1/staff/support/"+ticket+"/status", `{"status":"maybe"}`); w.Code != 400 {
		t.Fatalf("bad status: %d", w.Code)
	}
}

func timeNow() time.Time { return time.Now() }

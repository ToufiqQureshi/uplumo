package adksession

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/sessiontestsuite"
)

func TestPostgresService(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}

	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	// Clean up any existing test data to avoid cross-test contamination
	testAppName := fmt.Sprintf("test-postgres-service-%d", time.Now().UnixNano())
	_, _ = db.Exec(ctx, "DELETE FROM go_adk_sessions WHERE app_name LIKE $1", testAppName+"%")

	sessiontestsuite.RunServiceTests(t,
		sessiontestsuite.SuiteOptions{
			SupportsUserProvidedSessionID: true,
			ProvidesServerAssignedEventID: false,
			ChecksRequestedAuthConfigs:    true,
			AppName:                       testAppName,
		},
		func(_ *testing.T) session.Service {
			// Clean up database for this app before returning a new service
			// This ensures isolation between different test cases
			_, _ = db.Exec(ctx, "DELETE FROM go_adk_sessions WHERE app_name = $1", testAppName)
			return New(db)
		},
	)
}

// TestConcurrentEventAppends tests that multiple goroutines can safely append
// events to the same session and all events are stored in order.
func TestConcurrentEventAppends(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}

	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	svc := New(db)
	testAppName := fmt.Sprintf("concurrent-test-%d", time.Now().UnixNano())
	userID := "test-user"

	// Create a session
	createResp, err := svc.Create(ctx, &session.CreateRequest{
		AppName: testAppName,
		UserID:  userID,
		State:   map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	sess := createResp.Session

	// Launch 20 goroutines to append events concurrently
	const numGoroutines = 20
	var wg sync.WaitGroup
	var appendErrors atomic.Int32

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			// Create a unique event for each goroutine
			ev := &session.Event{
				InvocationID: fmt.Sprintf("invocation-%d", index),
				Author:       fmt.Sprintf("goroutine-%d", index),
				Timestamp:    platform.Now(ctx),
				Actions:      session.EventActions{StateDelta: make(map[string]any), ArtifactDelta: make(map[string]int64)},
			}

			if err := svc.AppendEvent(ctx, sess, ev); err != nil {
				t.Logf("AppendEvent error: %v", err)
				appendErrors.Add(1)
			}
		}(i)
	}

	wg.Wait()

	if appendErrors.Load() > 0 {
		t.Fatalf("got %d append errors", appendErrors.Load())
	}

	// Get the session and verify all events are present and in order
	getResp, err := svc.Get(ctx, &session.GetRequest{
		AppName:   testAppName,
		UserID:    userID,
		SessionID: sess.ID(),
	})
	if err != nil {
		t.Fatal(err)
	}

	events := getResp.Session.Events()
	if events.Len() != numGoroutines {
		t.Fatalf("got %d events, want %d", events.Len(), numGoroutines)
	}

	// Verify all events have unique IDs
	seenIDs := make(map[string]bool)
	for ev := range events.All() {
		if ev.ID == "" {
			t.Error("event has empty ID")
		}
		if seenIDs[ev.ID] {
			t.Errorf("duplicate event ID: %s", ev.ID)
		}
		seenIDs[ev.ID] = true
	}

	if len(seenIDs) != numGoroutines {
		t.Fatalf("got %d unique IDs, want %d", len(seenIDs), numGoroutines)
	}
}

// TestEventIDAssignment tests that events without IDs get assigned unique ones.
func TestEventIDAssignment(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}

	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	svc := New(db)
	testAppName := fmt.Sprintf("event-id-test-%d", time.Now().UnixNano())
	userID := "test-user"

	// Create a session
	createResp, err := svc.Create(ctx, &session.CreateRequest{
		AppName: testAppName,
		UserID:  userID,
		State:   map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	sess := createResp.Session

	// Append an event without an ID
	ev := &session.Event{
		InvocationID: "test-invocation",
		Author:       "test-author",
		Timestamp:    platform.Now(ctx),
		Actions:      session.EventActions{StateDelta: make(map[string]any), ArtifactDelta: make(map[string]int64)},
		// ID is intentionally not set
	}

	if err := svc.AppendEvent(ctx, sess, ev); err != nil {
		t.Fatal(err)
	}

	// Verify the event got an ID
	if ev.ID == "" {
		t.Error("event ID was not assigned")
	}

	// Verify the event is stored with the ID
	getResp, err := svc.Get(ctx, &session.GetRequest{
		AppName:   testAppName,
		UserID:    userID,
		SessionID: sess.ID(),
	})
	if err != nil {
		t.Fatal(err)
	}

	events := getResp.Session.Events()
	if events.Len() != 1 {
		t.Fatalf("got %d events, want 1", events.Len())
	}

	storedEvent := events.At(0)
	if storedEvent.ID != ev.ID {
		t.Errorf("stored event ID %q != assigned event ID %q", storedEvent.ID, ev.ID)
	}
}

// TestTempStateKeyRemoval tests that temporary state keys are removed on append.
func TestTempStateKeyRemoval(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}

	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	svc := New(db)
	testAppName := fmt.Sprintf("temp-key-test-%d", time.Now().UnixNano())
	userID := "test-user"

	// Create a session
	createResp, err := svc.Create(ctx, &session.CreateRequest{
		AppName: testAppName,
		UserID:  userID,
		State:   map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	sess := createResp.Session

	// Append an event with temporary state keys
	ev := &session.Event{
		InvocationID: "test-invocation",
		Author:       "test-author",
		Timestamp:    platform.Now(ctx),
		Actions: session.EventActions{
			StateDelta: map[string]any{
				"temp:should_be_removed": "value1",
				"user:should_be_kept":    "value2",
				"app:should_be_kept":     "value3",
				"regular_key":            "value4",
			},
			ArtifactDelta: make(map[string]int64),
		},
	}

	if err := svc.AppendEvent(ctx, sess, ev); err != nil {
		t.Fatal(err)
	}

	// Get the session and verify temp keys were removed
	getResp, err := svc.Get(ctx, &session.GetRequest{
		AppName:   testAppName,
		UserID:    userID,
		SessionID: sess.ID(),
	})
	if err != nil {
		t.Fatal(err)
	}

	events := getResp.Session.Events()
	if events.Len() != 1 {
		t.Fatalf("got %d events, want 1", events.Len())
	}

	storedEvent := events.At(0)
	stateDelta := storedEvent.Actions.StateDelta

	// Verify temp keys were removed but others kept
	if _, ok := stateDelta["temp:should_be_removed"]; ok {
		t.Error("temp state key was not removed")
	}
	if v, ok := stateDelta["user:should_be_kept"]; !ok || v != "value2" {
		t.Error("user state key was incorrectly removed or modified")
	}
	if v, ok := stateDelta["app:should_be_kept"]; !ok || v != "value3" {
		t.Error("app state key was incorrectly removed or modified")
	}
	if v, ok := stateDelta["regular_key"]; !ok || v != "value4" {
		t.Error("regular state key was incorrectly removed or modified")
	}
}

// The ADK runner keeps using the session it got from Get or Create and
// builds the model's history from it: an appended event and its state must
// show on that same session, or the newest user message never reaches the
// model (seen in GrowMy's tests on 17 Dec 2026).
func TestTheSessionYouAppendToSeesTheEvent(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}
	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	svc := New(db)
	app := fmt.Sprintf("live-session-test-%d", time.Now().UnixNano())
	created, err := svc.Create(ctx, &session.CreateRequest{AppName: app, UserID: "u"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, &session.GetRequest{AppName: app, UserID: "u", SessionID: created.Session.ID()})
	if err != nil {
		t.Fatal(err)
	}
	for _, sess := range []session.Session{created.Session, got.Session} {
		ev := session.NewEvent(ctx, "inv")
		ev.Author = "user"
		ev.Actions.StateDelta["topic"] = "pricing"
		if err := svc.AppendEvent(ctx, sess, ev); err != nil {
			t.Fatal(err)
		}
		if sess.Events().Len() == 0 || sess.Events().At(sess.Events().Len()-1).ID != ev.ID {
			t.Fatalf("the session does not see its own event: %d events", sess.Events().Len())
		}
		if v, err := sess.State().Get("topic"); err != nil || v != "pricing" {
			t.Fatalf("state = %v, %v", v, err)
		}
	}
	if err := created.Session.State().Set("note", "x"); err != nil {
		t.Fatal(err)
	}
	if v, _ := created.Session.State().Get("note"); v != "x" {
		t.Fatal("a Set on the session's state was lost")
	}
}

// Package adksession provides a PostgreSQL-backed implementation of
// google.golang.org/adk/v2/session.Service.
package adksession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/session"
)

// New creates a new Postgres-backed session service.
func New(db *pgxpool.Pool) session.Service {
	return &postgresService{db: db}
}

type postgresService struct {
	db *pgxpool.Pool
}

// Create implements session.Service.Create
func (s *postgresService) Create(ctx context.Context, req *session.CreateRequest) (*session.CreateResponse, error) {
	if req.AppName == "" || req.UserID == "" {
		return nil, fmt.Errorf("app_name and user_id are required, got app_name: %q, user_id: %q", req.AppName, req.UserID)
	}

	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = platform.NewUUID(ctx)
	}

	state := req.State
	if state == nil {
		state = make(map[string]any)
	}

	now := platform.Now(ctx)

	// Extract app and user deltas
	appDelta, userDelta, sessionDelta := extractStateDeltas(state)

	// Update app state if needed
	if len(appDelta) > 0 {
		if err := s.updateAppState(ctx, req.AppName, appDelta); err != nil {
			return nil, fmt.Errorf("update app state: %w", err)
		}
	}

	// Update user state if needed
	if len(userDelta) > 0 {
		if err := s.updateUserState(ctx, req.AppName, req.UserID, userDelta); err != nil {
			return nil, fmt.Errorf("update user state: %w", err)
		}
	}

	sessionStateJSON, err := json.Marshal(sessionDelta)
	if err != nil {
		return nil, fmt.Errorf("marshal session delta: %w", err)
	}

	// Insert session
	_, err = s.db.Exec(ctx,
		`INSERT INTO go_adk_sessions (app_name, user_id, id, state, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		req.AppName, req.UserID, sessionID, sessionStateJSON, now, now)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	// Merge states for response
	appState, _ := s.getAppState(ctx, req.AppName)
	userState, _ := s.getUserState(ctx, req.AppName, req.UserID)
	mergedState := mergeStates(appState, userState, sessionDelta)

	return &session.CreateResponse{
		Session: &dbSession{
			appName:        req.AppName,
			userID:         req.UserID,
			id:             sessionID,
			state:          mergedState,
			events:         []*session.Event{},
			lastUpdateTime: now,
			db:             s.db,
		},
	}, nil
}

// Get implements session.Service.Get
func (s *postgresService) Get(ctx context.Context, req *session.GetRequest) (*session.GetResponse, error) {
	appName, userID, sessionID := req.AppName, req.UserID, req.SessionID
	if appName == "" || userID == "" || sessionID == "" {
		return nil, fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", appName, userID, sessionID)
	}

	// Get session state
	var stateJSON []byte
	var updatedAt time.Time
	err := s.db.QueryRow(ctx,
		`SELECT state, updated_at FROM go_adk_sessions
		 WHERE app_name=$1 AND user_id=$2 AND id=$3`,
		appName, userID, sessionID).Scan(&stateJSON, &updatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", session.ErrNotFound, sessionID)
		}
		return nil, fmt.Errorf("get session: %w", err)
	}

	var sessionState map[string]any
	if err := json.Unmarshal(stateJSON, &sessionState); err != nil {
		return nil, fmt.Errorf("unmarshal session state: %w", err)
	}

	// Get events if not excluded
	var events []*session.Event
	if !req.ExcludeEvents {
		var rows pgx.Rows
		rows, err = s.db.Query(ctx,
			`SELECT event FROM go_adk_events
			 WHERE app_name=$1 AND user_id=$2 AND session_id=$3
			 ORDER BY seq`,
			appName, userID, sessionID)
		if err != nil {
			return nil, fmt.Errorf("query events: %w", err)
		}
		defer rows.Close()

		allEvents := []*session.Event{}
		for rows.Next() {
			var eventJSON []byte
			if err := rows.Scan(&eventJSON); err != nil {
				return nil, fmt.Errorf("scan event: %w", err)
			}
			var ev *session.Event
			if err := json.Unmarshal(eventJSON, &ev); err != nil {
				return nil, fmt.Errorf("unmarshal event: %w", err)
			}
			allEvents = append(allEvents, ev)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate events: %w", err)
		}

		// Apply filters: After and NumRecentEvents
		limit := len(allEvents)
		if req.NumRecentEvents > 0 {
			limit = min(limit, req.NumRecentEvents)
		}

		filtered := make([]*session.Event, 0, limit)
		for i := len(allEvents) - 1; i >= 0 && len(filtered) < limit; i-- {
			if !req.After.IsZero() && allEvents[i].Timestamp.Before(req.After) {
				continue
			}
			filtered = append(filtered, allEvents[i])
		}
		slices.Reverse(filtered)
		events = filtered
	}

	// Merge states
	appState, _ := s.getAppState(ctx, appName)
	userState, _ := s.getUserState(ctx, appName, userID)
	mergedState := mergeStates(appState, userState, sessionState)

	return &session.GetResponse{
		Session: &dbSession{
			appName:        appName,
			userID:         userID,
			id:             sessionID,
			state:          mergedState,
			events:         events,
			lastUpdateTime: updatedAt,
			db:             s.db,
		},
	}, nil
}

// List implements session.Service.List
func (s *postgresService) List(ctx context.Context, req *session.ListRequest) (*session.ListResponse, error) {
	appName := req.AppName
	if appName == "" {
		return nil, fmt.Errorf("app_name is required, got app_name: %q", appName)
	}

	var query string
	var args []any
	if req.UserID == "" {
		query = `SELECT app_name, user_id, id, state, updated_at FROM go_adk_sessions
		         WHERE app_name=$1
		         ORDER BY updated_at ASC, user_id ASC, id ASC`
		args = []any{appName}
	} else {
		query = `SELECT app_name, user_id, id, state, updated_at FROM go_adk_sessions
		         WHERE app_name=$1 AND user_id=$2
		         ORDER BY updated_at ASC, user_id ASC, id ASC`
		args = []any{appName, req.UserID}
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]session.Session, 0)
	for rows.Next() {
		var app, user, id string
		var stateJSON []byte
		var updatedAt time.Time
		if err := rows.Scan(&app, &user, &id, &stateJSON, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}

		var sessionState map[string]any
		if err := json.Unmarshal(stateJSON, &sessionState); err != nil {
			return nil, fmt.Errorf("unmarshal session state: %w", err)
		}

		// Merge states
		appState, _ := s.getAppState(ctx, app)
		userState, _ := s.getUserState(ctx, app, user)
		mergedState := mergeStates(appState, userState, sessionState)

		sessions = append(sessions, &dbSession{
			appName:        app,
			userID:         user,
			id:             id,
			state:          mergedState,
			events:         []*session.Event{},
			lastUpdateTime: updatedAt,
			db:             s.db,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}

	return &session.ListResponse{Sessions: sessions}, nil
}

// Delete implements session.Service.Delete
func (s *postgresService) Delete(ctx context.Context, req *session.DeleteRequest) error {
	appName, userID, sessionID := req.AppName, req.UserID, req.SessionID
	if appName == "" || userID == "" || sessionID == "" {
		return fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", appName, userID, sessionID)
	}

	_, err := s.db.Exec(ctx,
		`DELETE FROM go_adk_sessions WHERE app_name=$1 AND user_id=$2 AND id=$3`,
		appName, userID, sessionID)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}

// AppendEvent implements session.Service.AppendEvent
func (s *postgresService) AppendEvent(ctx context.Context, curSession session.Session, event *session.Event) error {
	if curSession == nil {
		return fmt.Errorf("session is nil")
	}
	if event == nil {
		return fmt.Errorf("event is nil")
	}
	if event.Partial {
		return nil
	}

	// Check requested auth configs
	if err := checkRequestedAuthConfigs(event.Actions.RequestedAuthConfigs); err != nil {
		return fmt.Errorf("cannot append event: %w", err)
	}

	// Assign event ID if missing
	if event.ID == "" {
		event.ID = platform.NewUUID(ctx)
	}

	appName := curSession.AppName()
	userID := curSession.UserID()
	sessionID := curSession.ID()

	// Use a transaction to ensure concurrent appends are safe and ordered
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx) // Ignore error; commit already succeeded or will be handled by error return
	}()

	// Lock the session row to prevent concurrent appends
	var exists bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM go_adk_sessions
		 WHERE app_name=$1 AND user_id=$2 AND id=$3 FOR UPDATE)`,
		appName, userID, sessionID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("lock session: %w", err)
	}
	if !exists {
		return fmt.Errorf("%w: %q, cannot apply event", session.ErrNotFound, sessionID)
	}

	// Trim temp keys from state delta
	trimmedEvent := trimTempDeltaState(event)
	eventJSON, err := json.Marshal(trimmedEvent)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	// Insert event
	_, err = tx.Exec(ctx,
		`INSERT INTO go_adk_events (app_name, user_id, session_id, id, event, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		appName, userID, sessionID, event.ID, eventJSON, event.Timestamp)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	// Update session state and last update time
	now := event.Timestamp
	if len(event.Actions.StateDelta) > 0 {
		appDelta, userDelta, sessionDelta := extractStateDeltas(event.Actions.StateDelta)

		// Update app state
		if len(appDelta) > 0 {
			if err := s.updateAppStateInTx(ctx, tx, appName, appDelta); err != nil {
				return fmt.Errorf("update app state: %w", err)
			}
		}

		// Update user state
		if len(userDelta) > 0 {
			if err := s.updateUserStateInTx(ctx, tx, appName, userID, userDelta); err != nil {
				return fmt.Errorf("update user state: %w", err)
			}
		}

		// Update session state
		if len(sessionDelta) > 0 {
			sessionStateJSON, err := json.Marshal(sessionDelta)
			if err != nil {
				return fmt.Errorf("marshal session delta: %w", err)
			}
			_, err = tx.Exec(ctx,
				`UPDATE go_adk_sessions SET state = state || $1, updated_at = $2
				 WHERE app_name=$3 AND user_id=$4 AND id=$5`,
				sessionStateJSON, now, appName, userID, sessionID)
			if err != nil {
				return fmt.Errorf("update session state: %w", err)
			}
		} else {
			// Just update the timestamp
			_, err = tx.Exec(ctx,
				`UPDATE go_adk_sessions SET updated_at = $1
				 WHERE app_name=$2 AND user_id=$3 AND id=$4`,
				now, appName, userID, sessionID)
			if err != nil {
				return fmt.Errorf("update session timestamp: %w", err)
			}
		}
	} else {
		// Just update the timestamp
		_, err = tx.Exec(ctx,
			`UPDATE go_adk_sessions SET updated_at = $1
			 WHERE app_name=$2 AND user_id=$3 AND id=$4`,
			now, appName, userID, sessionID)
		if err != nil {
			return fmt.Errorf("update session timestamp: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	// The runner keeps using the session it holds: it must see the event
	// and the state it just appended, as the in-memory service does.
	if live, ok := curSession.(*dbSession); ok {
		live.mu.Lock()
		live.events = append(live.events, trimmedEvent)
		if live.state == nil {
			live.state = map[string]any{}
		}
		for k, v := range event.Actions.StateDelta {
			live.state[k] = v
		}
		live.lastUpdateTime = now
		live.mu.Unlock()
	}
	return nil
}

// Helper methods

func (s *postgresService) getAppState(ctx context.Context, appName string) (map[string]any, error) {
	var stateJSON []byte
	err := s.db.QueryRow(ctx,
		`SELECT state FROM go_adk_app_state WHERE app_name=$1`,
		appName).Scan(&stateJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("get app state: %w", err)
	}

	var state map[string]any
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return nil, fmt.Errorf("unmarshal app state: %w", err)
	}
	return state, nil
}

func (s *postgresService) getUserState(ctx context.Context, appName, userID string) (map[string]any, error) {
	var stateJSON []byte
	err := s.db.QueryRow(ctx,
		`SELECT state FROM go_adk_user_state WHERE app_name=$1 AND user_id=$2`,
		appName, userID).Scan(&stateJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("get user state: %w", err)
	}

	var state map[string]any
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return nil, fmt.Errorf("unmarshal user state: %w", err)
	}
	return state, nil
}

func (s *postgresService) updateAppState(ctx context.Context, appName string, delta map[string]any) error {
	deltaJSON, err := json.Marshal(delta)
	if err != nil {
		return fmt.Errorf("marshal delta: %w", err)
	}

	_, err = s.db.Exec(ctx,
		`INSERT INTO go_adk_app_state (app_name, state) VALUES ($1, $2)
		 ON CONFLICT (app_name) DO UPDATE SET state = go_adk_app_state.state || $2`,
		appName, deltaJSON)
	return err
}

func (s *postgresService) updateUserState(ctx context.Context, appName, userID string, delta map[string]any) error {
	deltaJSON, err := json.Marshal(delta)
	if err != nil {
		return fmt.Errorf("marshal delta: %w", err)
	}

	_, err = s.db.Exec(ctx,
		`INSERT INTO go_adk_user_state (app_name, user_id, state) VALUES ($1, $2, $3)
		 ON CONFLICT (app_name, user_id) DO UPDATE SET state = go_adk_user_state.state || $3`,
		appName, userID, deltaJSON)
	return err
}

func (s *postgresService) updateAppStateInTx(ctx context.Context, tx pgx.Tx, appName string, delta map[string]any) error {
	deltaJSON, err := json.Marshal(delta)
	if err != nil {
		return fmt.Errorf("marshal delta: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO go_adk_app_state (app_name, state) VALUES ($1, $2)
		 ON CONFLICT (app_name) DO UPDATE SET state = go_adk_app_state.state || $2`,
		appName, deltaJSON)
	return err
}

func (s *postgresService) updateUserStateInTx(ctx context.Context, tx pgx.Tx, appName, userID string, delta map[string]any) error {
	deltaJSON, err := json.Marshal(delta)
	if err != nil {
		return fmt.Errorf("marshal delta: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO go_adk_user_state (app_name, user_id, state) VALUES ($1, $2, $3)
		 ON CONFLICT (app_name, user_id) DO UPDATE SET state = go_adk_user_state.state || $3`,
		appName, userID, deltaJSON)
	return err
}

// trimTempDeltaState removes temporary state keys from the event
func trimTempDeltaState(event *session.Event) *session.Event {
	if len(event.Actions.StateDelta) == 0 {
		return event
	}

	filteredStateDelta := make(map[string]any)
	for key, value := range event.Actions.StateDelta {
		if !strings.HasPrefix(key, session.KeyPrefixTemp) {
			filteredStateDelta[key] = value
		}
	}

	if len(filteredStateDelta) == len(event.Actions.StateDelta) {
		return event
	}

	eventCopy := *event
	eventCopy.Actions.StateDelta = filteredStateDelta
	return &eventCopy
}

// dbSession implements the session.Session interface
type dbSession struct {
	mu             sync.Mutex
	appName        string
	userID         string
	id             string
	state          map[string]any
	events         []*session.Event
	lastUpdateTime time.Time
	db             *pgxpool.Pool
}

func (s *dbSession) ID() string {
	return s.id
}

func (s *dbSession) AppName() string {
	return s.appName
}

func (s *dbSession) UserID() string {
	return s.userID
}

// State is the session's live state: a Set is seen by later reads of the
// same session, as with the in-memory service.
func (s *dbSession) State() session.State {
	return &dbState{s: s}
}

func (s *dbSession) Events() session.Events {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &dbEvents{events: slices.Clone(s.events)}
}

func (s *dbSession) LastUpdateTime() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastUpdateTime
}

// dbState implements session.State over its session's map.
type dbState struct {
	s *dbSession
}

func (st *dbState) Get(key string) (any, error) {
	st.s.mu.Lock()
	defer st.s.mu.Unlock()
	val, ok := st.s.state[key]
	if !ok {
		return nil, session.ErrStateKeyNotExist
	}
	return val, nil
}

func (st *dbState) Set(key string, value any) error {
	st.s.mu.Lock()
	defer st.s.mu.Unlock()
	if st.s.state == nil {
		st.s.state = map[string]any{}
	}
	st.s.state[key] = value
	return nil
}

func (st *dbState) All() iter.Seq2[string, any] {
	st.s.mu.Lock()
	stateCopy := maps.Clone(st.s.state)
	st.s.mu.Unlock()

	return func(yield func(key string, val any) bool) {
		for k, v := range stateCopy {
			if !yield(k, v) {
				return
			}
		}
	}
}

// dbEvents implements session.Events
type dbEvents struct {
	events []*session.Event
}

func (e *dbEvents) All() iter.Seq[*session.Event] {
	return func(yield func(*session.Event) bool) {
		for _, event := range e.events {
			if !yield(event) {
				return
			}
		}
	}
}

func (e *dbEvents) Len() int {
	return len(e.events)
}

func (e *dbEvents) At(i int) *session.Event {
	if i >= 0 && i < len(e.events) {
		return e.events[i]
	}
	return nil
}

var _ session.Service = (*postgresService)(nil)

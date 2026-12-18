package analyst

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// GrowMy's conversations. "New chat" starts a fresh one and keeps the
// earlier ones, so nothing the owner asked or was told is ever lost.

// maxChatsListed bounds the list of earlier chats the screen shows.
const maxChatsListed = 30

// ChatSummary is one conversation with GrowMy.
type ChatSummary struct {
	ID string `json:"id"`
	// Title is the chat's first question, or empty for a chat not used yet.
	Title     string    `json:"title"`
	Turns     int       `json:"turns"`
	CreatedAt time.Time `json:"createdAt"`
}

// ErrChatNotFound means the chat is not this website's.
var ErrChatNotFound = ValidationError("This chat is not on this website.")

// currentChat is the website's latest chat, started when there is none.
func (s *Service) currentChat(ctx context.Context, org, projectID string) (string, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT id FROM go_growmy_chats WHERE organization_id = $1 AND project_id = $2
		ORDER BY seq DESC LIMIT 1`, org, projectID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.startChat(ctx, org, projectID)
	}
	if err != nil {
		return "", fmt.Errorf("read current growmy chat: %w", err)
	}
	return id, nil
}

// chatFor is the chat a request names, checked to be this website's, or
// the current one when it names none.
func (s *Service) chatFor(ctx context.Context, org, projectID, chatID string) (string, error) {
	if chatID == "" {
		return s.currentChat(ctx, org, projectID)
	}
	var ok bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_growmy_chats WHERE id = $1 AND organization_id = $2 AND project_id = $3)`,
		chatID, org, projectID).Scan(&ok); err != nil {
		return "", fmt.Errorf("check growmy chat: %w", err)
	}
	if !ok {
		return "", ErrChatNotFound
	}
	return chatID, nil
}

func (s *Service) startChat(ctx context.Context, org, projectID string) (string, error) {
	id := "cht_" + rand.Text()
	if _, err := s.DB.Exec(ctx, `INSERT INTO go_growmy_chats (id, organization_id, project_id, created_at) VALUES ($1, $2, $3, $4)`,
		id, org, projectID, s.now()); err != nil {
		return "", fmt.Errorf("start growmy chat: %w", err)
	}
	return id, nil
}

// NewChat starts a fresh conversation and keeps the earlier ones. While the
// latest chat has no question yet it is reused, so clicks do not pile up
// empty chats.
func (s *Service) NewChat(ctx context.Context, org, projectID string) (string, error) {
	if _, err := s.project(ctx, org, projectID); err != nil {
		return "", err
	}
	current, err := s.currentChat(ctx, org, projectID)
	if err != nil {
		return "", err
	}
	var used bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_rifza_turns WHERE chat_id = $1)`, current).Scan(&used); err != nil {
		return "", fmt.Errorf("check growmy chat: %w", err)
	}
	if !used {
		return current, nil
	}
	return s.startChat(ctx, org, projectID)
}

// Chats lists the website's conversations, newest first. Free: rows only.
func (s *Service) Chats(ctx context.Context, org, projectID string) ([]ChatSummary, error) {
	if _, err := s.project(ctx, org, projectID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT c.id, c.created_at, count(t.id),
			COALESCE((SELECT question FROM go_rifza_turns f WHERE f.chat_id = c.id ORDER BY f.created_at LIMIT 1), '')
		FROM go_growmy_chats c LEFT JOIN go_rifza_turns t ON t.chat_id = c.id
		WHERE c.organization_id = $1 AND c.project_id = $2
		GROUP BY c.id ORDER BY c.seq DESC LIMIT $3`, org, projectID, maxChatsListed)
	if err != nil {
		return nil, fmt.Errorf("list growmy chats: %w", err)
	}
	chats, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ChatSummary, error) {
		var c ChatSummary
		err := row.Scan(&c.ID, &c.CreatedAt, &c.Turns, &c.Title)
		c.Title = clip(c.Title, 80)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("read growmy chats: %w", err)
	}
	return chats, nil
}

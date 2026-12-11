package preview

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gentalent/internal/messaging/domain"
	"gentalent/internal/messaging/port"
)

type Entry struct {
	ID       string   `json:"id,omitempty"`
	Sender   string   `json:"sender"`
	Text     string   `json:"text"`
	SentAt   string   `json:"sent_at,omitempty"`
	LinkedID string   `json:"linked_id,omitempty"`
	Mentions []string `json:"mentions,omitempty"`
}

type Feed struct {
	path  string
	group domain.Group
	now   func() time.Time
}

func NewFeed(path string, group domain.Group, now func() time.Time) *Feed {
	if now == nil {
		now = time.Now
	}
	return &Feed{path: path, group: group, now: now}
}

func (f *Feed) VerifyChat(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.group.ChatID == "" || f.group.AccountID == "" || len(f.group.Members) < 2 {
		return errors.New("preview feed requires a chat ID, account ID, and at least two members")
	}
	return nil
}

func (f *Feed) Messages(ctx context.Context, cursor string) (port.Page, error) {
	if err := ctx.Err(); err != nil {
		return port.Page{}, err
	}
	all, err := f.load()
	if err != nil {
		return port.Page{}, err
	}
	from := 0
	if cursor != "" {
		from, err = strconv.Atoi(cursor)
		if err != nil || from < 0 {
			return port.Page{}, fmt.Errorf("invalid preview cursor %q", cursor)
		}
	}
	if from >= len(all) {
		newest := cursor
		if newest == "" {
			newest = strconv.Itoa(len(all))
		}
		return port.Page{NewestCursor: newest}, nil
	}
	return port.Page{
		Messages:     all[from:],
		NewestCursor: strconv.Itoa(len(all)),
	}, nil
}

func (f *Feed) Retrieve(ctx context.Context, id string) (domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return domain.Message{}, err
	}
	all, err := f.load()
	if err != nil {
		return domain.Message{}, err
	}
	for _, msg := range all {
		if msg.ID == id {
			return msg, nil
		}
	}
	return domain.Message{}, port.ErrMessageMissing
}

func (f *Feed) Append(entry Entry) error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("create preview inbox dir: %w", err)
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal preview entry: %w", err)
	}
	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open preview inbox: %w", err)
	}
	_, writeErr := file.Write(append(line, '\n'))
	closeErr := file.Close()
	if writeErr != nil {
		return fmt.Errorf("write preview inbox: %w", writeErr)
	}
	return closeErr
}

func (f *Feed) load() ([]domain.Message, error) {
	file, err := os.Open(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open preview inbox: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var messages []domain.Message
	lineNumber := 0
	recordIndex := 0
	for scanner.Scan() {
		lineNumber++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		recordIndex++
		var entry Entry
		if err := json.Unmarshal([]byte(raw), &entry); err != nil {
			return nil, fmt.Errorf("preview inbox line %d: %w", lineNumber, err)
		}
		sentAt, err := parseTimestamp(entry.SentAt, f.now)
		if err != nil {
			return nil, fmt.Errorf("preview inbox line %d: %w", lineNumber, err)
		}
		id := entry.ID
		if id == "" {
			id = fmt.Sprintf("preview-msg-%d", recordIndex)
		}
		messages = append(messages, domain.Message{
			ID:        id,
			ChatID:    f.group.ChatID,
			AccountID: f.group.AccountID,
			Sender:    entry.Sender,
			Text:      entry.Text,
			SortKey:   fmt.Sprintf("%09d", recordIndex),
			LinkedID:  entry.LinkedID,
			SentAt:    sentAt,
			Mentions:  entry.Mentions,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read preview inbox: %w", err)
	}
	return messages, nil
}

func parseTimestamp(raw string, now func() time.Time) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return now().UTC(), nil
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts.UTC(), nil
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("invalid sent_at %q", raw)
}

package preview

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gentalent/internal/messaging/domain"
	"gentalent/internal/messaging/port"
)

func testPreviewGroup() domain.Group {
	return domain.Group{
		ChatID:    "preview-group",
		AccountID: "preview-account",
		Owner:     "member-alex",
		Members:   []string{"member-alex", "member-blair", "member-casey"},
	}
}

func TestFeedAppendPaginateAndRetrieve(t *testing.T) {
	inboxPath := filepath.Join(t.TempDir(), "inbox.jsonl")
	fixed := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	feed := NewFeed(inboxPath, testPreviewGroup(), func() time.Time { return fixed })

	if err := feed.VerifyChat(t.Context()); err != nil {
		t.Fatalf("VerifyChat: %v", err)
	}

	emptyPage, err := feed.Messages(t.Context(), "")
	if err != nil {
		t.Fatalf("initial Messages: %v", err)
	}
	if len(emptyPage.Messages) != 0 || emptyPage.NewestCursor != "0" {
		t.Fatalf("initial page = %+v, want empty with cursor 0", emptyPage)
	}

	if err := feed.Append(Entry{
		ID:     "preview-1",
		Sender: "member-alex",
		Text:   "!gt Ada Lovelace. Wrote the first computer program.",
		SentAt: fixed.Format(time.RFC3339Nano),
	}); err != nil {
		t.Fatalf("Append 1: %v", err)
	}

	page1, err := feed.Messages(t.Context(), emptyPage.NewestCursor)
	if err != nil {
		t.Fatalf("Messages page 1: %v", err)
	}
	if len(page1.Messages) != 1 || page1.NewestCursor != "1" {
		t.Fatalf("page1 = %+v", page1)
	}
	if page1.Messages[0].ID != "preview-1" || page1.Messages[0].Sender != "member-alex" {
		t.Fatalf("page1[0] = %+v", page1.Messages[0])
	}

	idlePage, err := feed.Messages(t.Context(), page1.NewestCursor)
	if err != nil {
		t.Fatalf("idle Messages: %v", err)
	}
	if len(idlePage.Messages) != 0 || idlePage.NewestCursor != "1" {
		t.Fatalf("idlePage = %+v, want empty with cursor 1", idlePage)
	}

	if err := feed.Append(Entry{
		Sender: "member-blair",
		Text:   "!Y 1",
	}); err != nil {
		t.Fatalf("Append 2: %v", err)
	}

	page2, err := feed.Messages(t.Context(), idlePage.NewestCursor)
	if err != nil {
		t.Fatalf("Messages page 2: %v", err)
	}
	if len(page2.Messages) != 1 || page2.NewestCursor != "2" {
		t.Fatalf("page2 = %+v", page2)
	}
	if page2.Messages[0].ID != "preview-msg-2" || !page2.Messages[0].SentAt.Equal(fixed) {
		t.Fatalf("page2[0] = %+v", page2.Messages[0])
	}

	got1, err := feed.Retrieve(t.Context(), "preview-1")
	if err != nil || got1.ID != "preview-1" {
		t.Fatalf("Retrieve preview-1 = %+v, err = %v", got1, err)
	}
	got2, err := feed.Retrieve(t.Context(), "preview-msg-2")
	if err != nil || got2.ID != "preview-msg-2" {
		t.Fatalf("Retrieve preview-msg-2 = %+v, err = %v", got2, err)
	}
	if _, err := feed.Retrieve(t.Context(), "missing-id"); !errors.Is(err, port.ErrMessageMissing) {
		t.Fatalf("Retrieve missing = %v, want ErrMessageMissing", err)
	}
}

func TestFeedMinimalJSONLLinesAndVerifyChatValidation(t *testing.T) {
	inboxPath := filepath.Join(t.TempDir(), "inbox.jsonl")
	fixed := time.Date(2026, 12, 1, 11, 30, 0, 0, time.UTC)
	if err := os.WriteFile(inboxPath, []byte("\n{\"sender\":\"member-casey\",\"text\":\"!gtstatus\"}\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	feed := NewFeed(inboxPath, testPreviewGroup(), func() time.Time { return fixed })
	page, err := feed.Messages(t.Context(), "")
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(page.Messages) != 1 || page.NewestCursor != "1" {
		t.Fatalf("page = %+v", page)
	}
	msg := page.Messages[0]
	if msg.ID != "preview-msg-1" || msg.SortKey != "000000001" || !msg.SentAt.Equal(fixed) {
		t.Fatalf("msg = %+v", msg)
	}

	badFeed := NewFeed(inboxPath, domain.Group{ChatID: "preview-group", AccountID: "preview-account", Members: []string{"member-alex"}}, nil)
	if err := badFeed.VerifyChat(t.Context()); err == nil {
		t.Fatal("VerifyChat accepted group with fewer than 2 members")
	}
}

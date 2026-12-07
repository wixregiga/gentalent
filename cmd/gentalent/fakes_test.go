package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	aidomain "gentalent/internal/ai/domain"
	aiport "gentalent/internal/ai/port"
	mdomain "gentalent/internal/messaging/domain"
	"gentalent/internal/messaging/port"
)

type fakeChat struct {
	mu        sync.Mutex
	group     mdomain.Group
	clock     time.Time
	log       []mdomain.Message
	sent      []mdomain.Outgoing
	unread    map[string]bool
	reactions map[string][]mdomain.Reaction
}

func newFakeChat(group mdomain.Group, start time.Time) *fakeChat {
	return &fakeChat{group: group, clock: start, unread: map[string]bool{}, reactions: map[string][]mdomain.Reaction{}}
}

func (c *fakeChat) tick() time.Time {
	c.clock = c.clock.Add(time.Second)
	return c.clock
}

func (c *fakeChat) say(sender, text string) string {
	return c.reply(sender, text, "")
}

func (c *fakeChat) reply(sender, text, linkedID string) string {
	return c.replyAt(sender, text, linkedID, time.Time{})
}

func (c *fakeChat) sayAt(sender, text string, at time.Time) string {
	return c.replyAt(sender, text, "", at)
}

func (c *fakeChat) replyAt(sender, text, linkedID string, at time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	sentAt := at
	if sentAt.IsZero() {
		sentAt = c.tick()
	} else {
		c.clock = sentAt
	}
	id := fmt.Sprintf("member-message-%d", len(c.log)+1)
	c.log = append(c.log, mdomain.Message{
		ID: id, ChatID: c.group.ChatID, AccountID: c.group.AccountID, Sender: sender, Text: text,
		SortKey: strconv.Itoa(len(c.log)), SentAt: sentAt, LinkedID: linkedID,
	})
	return id
}

func (c *fakeChat) react(messageID, sender, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reactions[messageID] = append(c.reactions[messageID], mdomain.Reaction{Sender: sender, Key: key})
}

func (c *fakeChat) setReactions(messageID, sender string, keys ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := make([]mdomain.Reaction, 0, len(c.reactions[messageID])+len(keys))
	for _, r := range c.reactions[messageID] {
		if r.Sender != sender {
			kept = append(kept, r)
		}
	}
	for _, key := range keys {
		kept = append(kept, mdomain.Reaction{Sender: sender, Key: key})
	}
	c.reactions[messageID] = kept
}

func (c *fakeChat) unreadable(messageID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.unread[messageID] = true
}

func (c *fakeChat) readable(messageID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.unread, messageID)
}

func (c *fakeChat) delivered() []mdomain.Outgoing {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]mdomain.Outgoing(nil), c.sent...)
}

func (c *fakeChat) VerifyChat(ctx context.Context) error {
	return ctx.Err()
}

func (c *fakeChat) Messages(ctx context.Context, cursor string) (port.Page, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	from := 0
	if cursor != "" {
		var err error
		if from, err = strconv.Atoi(cursor); err != nil {
			return port.Page{}, err
		}
	}
	return port.Page{Messages: append([]mdomain.Message(nil), c.log[from:]...), NewestCursor: strconv.Itoa(len(c.log))}, nil
}

func (c *fakeChat) Retrieve(ctx context.Context, id string) (mdomain.Message, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unread[id] {
		return mdomain.Message{}, errors.New("platform unreachable")
	}
	if final, pending := strings.CutPrefix(id, "pending-"); pending {
		return mdomain.Message{ID: "sent-" + final, FromAccount: true, Status: mdomain.Confirmed}, nil
	}
	for _, message := range c.log {
		if message.ID == id {
			message.Reactions = slices.Clone(c.reactions[id])
			return message, nil
		}
	}
	return mdomain.Message{}, port.ErrMessageMissing
}

func (c *fakeChat) Send(ctx context.Context, reply mdomain.Outgoing) (port.Receipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, reply)
	number := strconv.Itoa(len(c.sent))
	own := mdomain.Message{
		ID: "sent-" + number, ChatID: c.group.ChatID, AccountID: c.group.AccountID, Sender: c.group.Owner,
		Text: reply.Text, SortKey: strconv.Itoa(len(c.log)), SentAt: c.tick(), FromAccount: true,
	}
	if reply.Attachment != "" {
		own.Attachments = []mdomain.Attachment{{Name: filepath.Base(reply.Attachment)}}
	}
	c.log = append(c.log, own)
	return port.Receipt{PendingID: "pending-" + number}, nil
}

type blockingAgent struct {
	started    chan string
	release    chan struct{}
	mu         sync.Mutex
	runs       int
	canceled   int
	identified int
	sameJudged int
	sameResult aidomain.SameAnswer
}

func newBlockingAgent() *blockingAgent {
	return &blockingAgent{started: make(chan string, 10), release: make(chan struct{})}
}

func (a *blockingAgent) Run(ctx context.Context, task aiport.Task) (aidomain.Manifest, error) {
	a.mu.Lock()
	a.runs++
	a.mu.Unlock()
	if err := os.MkdirAll(task.Raw, 0o700); err != nil {
		return aidomain.Manifest{}, err
	}
	a.started <- task.Folder
	select {
	case <-a.release:
	case <-ctx.Done():
		a.mu.Lock()
		a.canceled++
		a.mu.Unlock()
		return aidomain.Manifest{}, ctx.Err()
	}
	photos := make([]aidomain.PhotoSource, aidomain.PhotoCount)
	for i := range photos {
		name := fmt.Sprintf("0%d.jpg", i+1)
		if err := os.WriteFile(filepath.Join(task.Raw, name), []byte("raw"), 0o600); err != nil {
			return aidomain.Manifest{}, err
		}
		photos[i] = aidomain.PhotoSource{File: name, PageURL: "https://example.test/page", ImageURL: "https://example.test/image", Caption: "Shot"}
	}
	return aidomain.NewManifest("Example Person", "A fictional person.", photos)
}

func (a *blockingAgent) Identify(ctx context.Context, task aiport.Task) (aidomain.WhoAnswer, error) {
	a.mu.Lock()
	a.identified++
	a.mu.Unlock()
	if err := os.MkdirAll(task.Raw, 0o700); err != nil {
		return aidomain.WhoAnswer{}, err
	}
	a.started <- task.Folder
	select {
	case <-a.release:
	case <-ctx.Done():
		a.mu.Lock()
		a.canceled++
		a.mu.Unlock()
		return aidomain.WhoAnswer{}, ctx.Err()
	}
	if err := os.WriteFile(filepath.Join(task.Raw, "photo.jpg"), []byte("raw"), 0o600); err != nil {
		return aidomain.WhoAnswer{}, err
	}
	return aidomain.NewWhoAnswer(true, "Ada Lovelace", "She wrote the first published computer program.", "https://example.test/ada-lovelace", "photo.jpg")
}

func (a *blockingAgent) JudgeSame(ctx context.Context, task aiport.Task) (aidomain.SameAnswer, error) {
	a.mu.Lock()
	a.sameJudged++
	result := a.sameResult
	a.mu.Unlock()
	if err := os.MkdirAll(task.Raw, 0o700); err != nil {
		return aidomain.SameAnswer{}, err
	}
	a.started <- task.Folder
	select {
	case <-a.release:
	case <-ctx.Done():
		a.mu.Lock()
		a.canceled++
		a.mu.Unlock()
		return aidomain.SameAnswer{}, ctx.Err()
	}
	if result.Reason == "" {
		return aidomain.NewSameAnswer(true, "Same public figure.")
	}
	return result, nil
}

func (a *blockingAgent) identifications() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.identified
}

func (a *blockingAgent) sameJudgements() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sameJudged
}

func (a *blockingAgent) counts() (runs, canceled int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs, a.canceled
}

type copyingImages struct{}

func (copyingImages) Check(ctx context.Context, path string) error {
	return ctx.Err()
}

func (copyingImages) Optimize(ctx context.Context, source, destination string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return os.WriteFile(destination, data, 0o600)
}

func (copyingImages) Stitch(ctx context.Context, photos []string, destination string) error {
	return os.WriteFile(destination, []byte(strings.Join(photos, "|")), 0o600)
}

type portraitAgent struct {
	started  chan string
	release  chan struct{}
	mu       sync.Mutex
	runs     int
	canceled int
	inFlight int
	most     int
}

func newPortraitAgent() *portraitAgent {
	return &portraitAgent{started: make(chan string, 10), release: make(chan struct{})}
}

func (a *portraitAgent) FindPortrait(ctx context.Context, task aiport.Task) (aidomain.ChampionPortraitAnswer, error) {
	a.mu.Lock()
	a.runs++
	a.inFlight++
	a.most = max(a.most, a.inFlight)
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.inFlight--
		a.mu.Unlock()
	}()
	if err := os.MkdirAll(task.Raw, 0o700); err != nil {
		return aidomain.ChampionPortraitAnswer{}, err
	}
	a.started <- task.Folder
	select {
	case <-a.release:
	case <-ctx.Done():
		a.mu.Lock()
		a.canceled++
		a.mu.Unlock()
		return aidomain.ChampionPortraitAnswer{}, ctx.Err()
	}
	if err := writeTestJPEG(filepath.Join(task.Raw, "champion.jpg")); err != nil {
		return aidomain.ChampionPortraitAnswer{}, err
	}
	return aidomain.NewChampionPortraitAnswer(true, "champion.jpg", "https://example.test/portrait", "A fictional portrait.")
}

func (a *portraitAgent) counts() (runs, canceled, most int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runs, a.canceled, a.most
}

func writeTestJPEG(path string) error {
	img := image.NewRGBA(image.Rect(0, 0, 96, 128))
	for y := range 128 {
		for x := range 96 {
			img.Set(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 2), B: 120, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(file, img, nil); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

type recordingCreator struct {
	mu       sync.Mutex
	subjects []aidomain.ChampionSubject
}

func (c *recordingCreator) Create(ctx context.Context, subject aidomain.ChampionSubject) (aidomain.ChampionMediaResult, error) {
	c.mu.Lock()
	c.subjects = append(c.subjects, subject)
	c.mu.Unlock()
	if err := os.MkdirAll(subject.Dir, 0o700); err != nil {
		return aidomain.ChampionMediaResult{}, err
	}
	if err := writeTestJPEG(subject.PortraitPath()); err != nil {
		return aidomain.ChampionMediaResult{}, err
	}
	return aidomain.ChampionMediaResult{Path: subject.PortraitPath(), Provider: "recorded"}, nil
}

func (c *recordingCreator) created() []aidomain.ChampionSubject {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.subjects)
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(by)
}

func (c *testClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

type gatedReader struct {
	*fakeChat
	mu      sync.Mutex
	want    int
	arrived int
	gate    chan struct{}
}

func newGatedReader(chat *fakeChat) *gatedReader {
	return &gatedReader{fakeChat: chat}
}

func (r *gatedReader) expectTogether(want int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.want, r.arrived, r.gate = want, 0, make(chan struct{})
}

func (r *gatedReader) Retrieve(ctx context.Context, id string) (mdomain.Message, error) {
	r.mu.Lock()
	gate := r.gate
	waiting := gate != nil && r.arrived < r.want
	if waiting {
		r.arrived++
		if r.arrived == r.want {
			close(gate)
		}
	}
	r.mu.Unlock()
	if waiting {
		select {
		case <-gate:
		case <-time.After(5 * time.Second):
			return mdomain.Message{}, errors.New("reaction fetches ran one at a time")
		case <-ctx.Done():
			return mdomain.Message{}, ctx.Err()
		}
	}
	return r.fakeChat.Retrieve(ctx, id)
}

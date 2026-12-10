package command_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

const (
	ada   = domain.MemberID("member-ada")
	grace = domain.MemberID("member-grace")
	alan  = domain.MemberID("member-alan")
)

var (
	voters      = []domain.MemberID{ada, grace, alan}
	novemberDay = time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	showTime    = time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
)

type storedGroup struct {
	t           *testing.T
	settings    domain.Settings
	persons     []domain.Person
	nominations []domain.Nomination
	shames      []domain.Shame
	nameFixes   []domain.NameFix
	whoSearches []domain.WhoSearch
	sameChecks  []domain.SameCheck
	awardShows  []domain.AwardShow
	faceOffs    []domain.FaceOff
	handled     map[string]bool
	replies     []port.Reply
}

func (s *storedGroup) load() (*domain.Group, error) {
	return domain.NewGroup("group-test", voters, s.settings, s.persons, s.nominations, s.shames, s.nameFixes, s.whoSearches, s.sameChecks, s.awardShows, s.faceOffs)
}

func (s *storedGroup) Apply(_ context.Context, messageID string, change port.Change) error {
	if messageID != "" && s.handled[messageID] {
		return nil
	}
	group, err := s.load()
	if err != nil {
		return err
	}
	replies, err := change(group)
	if err != nil {
		return err
	}
	s.persons, s.nominations, s.shames = group.Persons(), group.Nominations(), group.Shames()
	s.nameFixes, s.whoSearches, s.sameChecks = group.NameFixes(), group.WhoSearches(), group.SameChecks()
	s.awardShows, s.faceOffs = group.AwardShows(), group.FaceOffs()
	if messageID != "" {
		s.handled[messageID] = true
	}
	s.replies = append(s.replies, replies...)
	return nil
}

func (s *storedGroup) group() *domain.Group {
	s.t.Helper()
	group, err := s.load()
	if err != nil {
		s.t.Fatalf("reload the Group: %v", err)
	}
	return group
}

func certified(names ...string) ([]domain.Person, []domain.Nomination) {
	persons := make([]domain.Person, len(names))
	nominations := make([]domain.Nomination, len(names))
	for i, name := range names {
		id := domain.PersonID(name)
		persons[i] = domain.Person{ID: id, Name: name, Spellings: []domain.Spelling{domain.Spelling(name)}}
		nominations[i] = domain.Nomination{
			Number:      domain.NominationNumber(i + 1),
			Person:      id,
			Nominator:   ada,
			Status:      domain.Certified,
			Votes:       map[domain.MemberID]domain.Vote{ada: domain.Yes, grace: domain.Yes, alan: domain.Yes},
			NominatedAt: novemberDay.Add(-time.Hour),
			LockedAt:    novemberDay,
			FinalizedAt: novemberDay.Add(time.Duration(i) * time.Hour),
			Photos:      domain.PhotosFound,
			Strip:       "/photos/" + name + "/strip.jpg",
		}
	}
	return persons, nominations
}

func newStore(t *testing.T, pacing domain.AwardShowPacing, names ...string) *storedGroup {
	persons, nominations := certified(names...)
	return &storedGroup{
		t: t,
		settings: domain.Settings{
			GroupOpenNominationLimit:      3,
			MemberOpenNominationLimit:     3,
			SingleMessageNominationLimit:  3,
			NameFixAgreementPercentage:    100,
			NameFixWindow:                 24 * time.Hour,
			SamePersonAgreementPercentage: 100,
			SamePersonWindow:              24 * time.Hour,
			FaceOffWindow:                 24 * time.Hour,
			RenominationLimit:             1,
			Creator:                       ada,
			AwardShowPacing:               pacing,
			AwardShowAutoMonthly:          true,
		},
		persons:     persons,
		nominations: nominations,
		handled:     map[string]bool{},
	}
}

func capture[T any](calls *int, got *T) port.Present[T] {
	return func(_ *domain.Group, value T, err error) ([]port.Reply, error) {
		*calls++
		*got = value
		return nil, err
	}
}

func TestAwardShowRunsThroughItsHandlers(t *testing.T) {
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Grace Hopper", "Alan Turing")
	ctx := context.Background()

	var starts int
	var started domain.AwardShowStartOutcome
	start := command.StartAwardShow{MessageID: "message-start", By: ada, Kind: domain.AwardMonthly, Period: "2026-11", At: showTime, Seed: 4}
	handler := command.StartAwardShowHandler{Groups: store}
	if err := handler.Handle(ctx, start, capture(&starts, &started)); err != nil {
		t.Fatalf("StartAwardShow: %v", err)
	}
	if err := handler.Handle(ctx, start, capture(&starts, &started)); err != nil || starts != 1 {
		t.Fatalf("a redelivered start message runs once, ran %d times: %v", starts, err)
	}
	if show, _ := store.group().AwardShow(started.Show); started.Opened == 0 || len(show.Entrants) != 3 {
		t.Fatalf("the creator's AwardShow opens its first FaceOff, got %+v with %+v", started, show)
	}

	at := showTime
	var closes int
	var closed domain.FaceOffCloseOutcome
	closer := command.CloseDueFaceOffHandler{Groups: store}
	for range 4 {
		if err := closer.Handle(ctx, command.CloseDueFaceOff{Now: at, Seed: 1}, capture(&closes, &closed)); err != nil || closes != 0 {
			t.Fatalf("nothing closes before it is due: %d closes, %v", closes, err)
		}
		var votes int
		var vote domain.FaceOffVoteOutcome
		for _, voter := range voters {
			cast := command.CastFaceOffVote{MessageID: "vote-" + string(voter) + at.Format(time.RFC3339), By: voter, Choice: domain.ChoiceFirst, At: at}
			if err := (command.CastFaceOffVoteHandler{Groups: store}).Handle(ctx, cast, capture(&votes, &vote)); err != nil {
				t.Fatalf("CastFaceOffVote: %v", err)
			}
		}
		if !vote.AllVoted {
			t.Fatalf("the last vote reports every Member voted, got %+v", vote)
		}
		at = at.Add(domain.ResultDelay)
		if err := closer.Handle(ctx, command.CloseDueFaceOff{Now: at, Seed: 1}, capture(&closes, &closed)); err != nil || closes != 1 {
			t.Fatalf("the FaceOff closes a minute after every vote: %d closes, %v", closes, err)
		}
		closes = 0
		if closed.Completed {
			break
		}
		at = at.Add(time.Minute)
	}
	crowned, _ := store.group().AwardShow(closed.Show)
	if !closed.Completed || crowned.Champion == "" || crowned.Champion != closed.Winner {
		t.Fatalf("the AwardShow crowns a Champion, got %+v", crowned)
	}

	jobs, err := command.ClaimChampionMediaHandler{Groups: store}.Handle(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("one champion media job, got %+v, %v", jobs, err)
	}
	job := jobs[0]
	if job.ChampionName != string(crowned.Champion) || job.FallbackPhoto != "/photos/"+job.ChampionName+"/strip.jpg" || job.Period != "2026-11" {
		t.Fatalf("the job names the Champion and their saved photo, got %+v", job)
	}
	if again, err := (command.ClaimChampionMediaHandler{Groups: store}).Handle(ctx); err != nil || len(again) != 0 {
		t.Fatalf("champion media is claimed once, got %+v, %v", again, err)
	}

	var finishes int
	var finished domain.AwardShow
	finish := command.FinishChampionMedia{Show: job.Show, Done: true, Path: "/media/champion.jpg", Provider: "crowned_photo"}
	if err := (command.FinishChampionMediaHandler{Groups: store}).Handle(ctx, finish, capture(&finishes, &finished)); err != nil {
		t.Fatal(err)
	}
	if stored, _ := store.group().AwardShow(job.Show); stored.ChampionMedia != domain.ChampionMediaReady || stored.ChampionMediaPath != "/media/champion.jpg" {
		t.Fatalf("the finished media is stored, got %+v", stored)
	}
}

func TestRefusedAwardShowCommandsChangeNothing(t *testing.T) {
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Grace Hopper")
	ctx := context.Background()
	var calls int
	var outcome domain.AwardShowStartOutcome
	err := command.StartAwardShowHandler{Groups: store}.Handle(ctx, command.StartAwardShow{MessageID: "message-grace", By: grace, Kind: domain.AwardAllTime, At: showTime}, capture(&calls, &outcome))
	var refused domain.Refusal
	if !errors.As(err, &refused) || refused.Rule != domain.OnDemandAwardShowStartedOnlyByCreator || calls != 1 {
		t.Fatalf("a Member who is not the creator is refused, got %v after %d calls", err, calls)
	}
	if len(store.awardShows) != 0 || store.handled["message-grace"] {
		t.Fatal("a refused start stores nothing and leaves the message unhandled")
	}

	var cancels int
	var cancelled domain.AwardShow
	err = command.CancelAwardShowHandler{Groups: store}.Handle(ctx, command.CancelAwardShow{MessageID: "message-cancel", By: ada, At: showTime}, capture(&cancels, &cancelled))
	if !errors.As(err, &refused) || refused.Rule != domain.NoActiveAwardShow {
		t.Fatalf("cancelling without an active AwardShow is refused, got %v", err)
	}
}

func TestAutoStartedAwardShowOpensWhenDue(t *testing.T) {
	store := newStore(t, domain.AwardPacingRandom, "Ada Lovelace", "Grace Hopper", "Alan Turing", "Katherine Johnson")
	ctx := context.Background()
	auto := command.AutoStartAwardShowHandler{Groups: store}

	var starts int
	var started domain.AwardShowStartOutcome
	if err := auto.Handle(ctx, command.AutoStartAwardShow{Now: novemberDay.Add(48 * time.Hour), Seed: 1}, capture(&starts, &started)); err != nil || starts != 0 {
		t.Fatalf("nothing is due during November: %d starts, %v", starts, err)
	}
	december := time.Date(2026, 12, 1, 0, 5, 0, 0, time.UTC)
	if err := auto.Handle(ctx, command.AutoStartAwardShow{Now: december, Seed: 1}, capture(&starts, &started)); err != nil || starts != 1 {
		t.Fatalf("November's AwardShow starts on December 1st: %d starts, %v", starts, err)
	}
	if show, _ := store.group().AwardShow(started.Show); show.Period != "2026-11" || show.StartedBy != "" || started.Opened != 0 {
		t.Fatalf("a scheduled AwardShow waits for its first FaceOff, got %+v", show)
	}
	if err := auto.Handle(ctx, command.AutoStartAwardShow{Now: december.Add(time.Hour), Seed: 2}, capture(&starts, &started)); err != nil || starts != 1 {
		t.Fatalf("a running AwardShow is not started twice: %d starts, %v", starts, err)
	}

	waiting, ok := store.group().WaitingFaceOff()
	if !ok {
		t.Fatal("the first FaceOff waits for its time")
	}
	opener := command.OpenDueFaceOffHandler{Groups: store}
	var opens int
	var opened domain.FaceOff
	if err := opener.Handle(ctx, command.OpenDueFaceOff{Now: waiting.ScheduledAt.Add(-time.Minute)}, capture(&opens, &opened)); err != nil || opens != 0 {
		t.Fatalf("the FaceOff waits until its time: %d opens, %v", opens, err)
	}
	if err := opener.Handle(ctx, command.OpenDueFaceOff{Now: waiting.ScheduledAt}, capture(&opens, &opened)); err != nil || opens != 1 {
		t.Fatalf("the FaceOff opens when due: %d opens, %v", opens, err)
	}
	if opened.Number != waiting.Number || opened.Status != domain.FaceOffOpen {
		t.Fatalf("the waiting FaceOff opened, got %+v", opened)
	}

	var reactions int
	var counted []domain.FaceOffVoteOutcome
	count := command.CountFaceOffReactions{FaceOff: waiting.Number, Reactions: map[domain.MemberID]domain.FaceOffChoice{grace: domain.ChoiceSecond}, At: waiting.ScheduledAt.Add(time.Minute)}
	if err := (command.CountFaceOffReactionsHandler{Groups: store}).Handle(ctx, count, capture(&reactions, &counted)); err != nil || len(counted) != 1 {
		t.Fatalf("a reaction casts a vote: %+v, %v", counted, err)
	}

	var summons int
	var summoned domain.FaceOff
	err := command.SummonNextFaceOffHandler{Groups: store}.Handle(ctx, command.SummonNextFaceOff{MessageID: "message-next", By: alan, At: waiting.ScheduledAt.Add(time.Hour)}, capture(&summons, &summoned))
	var refused domain.Refusal
	if !errors.As(err, &refused) || refused.Rule != domain.OneOpenFaceOffPerAwardShow {
		t.Fatalf("no FaceOff is summoned while one is open, got %v", err)
	}

	expired := waiting.ScheduledAt.Add(store.settings.FaceOffWindow)
	var closes int
	var closed domain.FaceOffCloseOutcome
	if err := (command.CloseDueFaceOffHandler{Groups: store}).Handle(ctx, command.CloseDueFaceOff{Now: expired, Seed: 1}, capture(&closes, &closed)); err != nil || closes != 1 {
		t.Fatalf("the FaceOff closes when its window expires: %d closes, %v", closes, err)
	}
	if closed.Winner != waiting.Second || closed.NextScheduled == 0 {
		t.Fatalf("Grace's vote decides and the next FaceOff is scheduled, got %+v", closed)
	}
	if err := (command.SummonNextFaceOffHandler{Groups: store}).Handle(ctx, command.SummonNextFaceOff{MessageID: "message-next", By: alan, At: expired.Add(time.Minute)}, capture(&summons, &summoned)); err != nil {
		t.Fatal(err)
	}
	if summoned.Number != closed.NextScheduled || summoned.Status != domain.FaceOffOpen {
		t.Fatalf("any Member summons the next FaceOff early, got %+v", summoned)
	}
}

func TestInterruptedChampionMediaIsAbandoned(t *testing.T) {
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Grace Hopper")
	ctx := context.Background()
	var calls int
	var started domain.AwardShowStartOutcome
	if err := (command.StartAwardShowHandler{Groups: store}).Handle(ctx, command.StartAwardShow{By: ada, Kind: domain.AwardAllTime, At: showTime}, capture(&calls, &started)); err != nil {
		t.Fatal(err)
	}
	var closes int
	var closed domain.FaceOffCloseOutcome
	expired := showTime.Add(store.settings.FaceOffWindow)
	if err := (command.CloseDueFaceOffHandler{Groups: store}).Handle(ctx, command.CloseDueFaceOff{Now: expired, Seed: 3}, capture(&closes, &closed)); err != nil || !closed.Completed {
		t.Fatalf("a two-Person AwardShow ends with its only FaceOff: %+v, %v", closed, err)
	}
	if decided, _ := store.group().FaceOff(closed.Closed); decided.DecidedBy != domain.DecisionCoinFlip {
		t.Fatalf("a 0-0 FaceOff falls to a coin flip, got %s", decided.DecidedBy)
	}
	if jobs, err := (command.ClaimChampionMediaHandler{Groups: store}).Handle(ctx); err != nil || len(jobs) != 1 {
		t.Fatalf("ClaimChampionMedia: %+v, %v", jobs, err)
	}
	var abandons int
	var abandoned []domain.AwardShow
	if err := (command.AbandonInterruptedChampionMediaHandler{Groups: store}).Handle(ctx, capture(&abandons, &abandoned)); err != nil || len(abandoned) != 1 {
		t.Fatalf("the interrupted job fails: %+v, %v", abandoned, err)
	}
	if abandoned[0].ChampionMedia != domain.ChampionMediaFailed {
		t.Fatalf("got %+v", abandoned[0])
	}
}

func TestTextVoteForAnotherFaceOffIsRefusedAndLeftUnhandled(t *testing.T) {
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Grace Hopper", "Alan Turing")
	ctx := context.Background()
	var calls int
	var started domain.AwardShowStartOutcome
	if err := (command.StartAwardShowHandler{Groups: store}).Handle(ctx, command.StartAwardShow{By: ada, Kind: domain.AwardAllTime, At: showTime, Seed: 1}, capture(&calls, &started)); err != nil {
		t.Fatal(err)
	}
	var votes int
	var vote domain.FaceOffVoteOutcome
	stale := command.CastFaceOffVote{MessageID: "message-stale", By: grace, Target: started.Opened + 1, Choice: domain.ChoiceFirst, At: showTime.Add(time.Minute)}
	err := command.CastFaceOffVoteHandler{Groups: store}.Handle(ctx, stale, capture(&votes, &vote))
	var refused domain.Refusal
	if !errors.As(err, &refused) || refused.Rule != domain.NoOpenFaceOff || refused.FaceOff != started.Opened+1 {
		t.Fatalf("a vote naming another FaceOff is refused, got %v", err)
	}
	if opened, _ := store.group().FaceOff(started.Opened); len(opened.Votes) != 0 || store.handled["message-stale"] {
		t.Fatalf("the refused vote counts nowhere, got %+v", opened.Votes)
	}
	named := command.CastFaceOffVote{MessageID: "message-named", By: grace, Target: started.Opened, Choice: domain.ChoiceFirst, At: showTime.Add(time.Minute)}
	if err := (command.CastFaceOffVoteHandler{Groups: store}).Handle(ctx, named, capture(&votes, &vote)); err != nil || vote.FaceOff != started.Opened {
		t.Fatalf("a vote naming the open FaceOff counts: %+v, %v", vote, err)
	}
}

func finalBetweenAliases(t *testing.T, mode domain.SamePersonMode, status domain.SameCheckStatus) (*storedGroup, domain.FaceOffNumber) {
	t.Helper()
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Ada Lovlace")
	store.settings.SamePersonMode = mode
	var calls int
	var started domain.AwardShowStartOutcome
	if err := (command.StartAwardShowHandler{Groups: store}).Handle(context.Background(), command.StartAwardShow{By: ada, Kind: domain.AwardAllTime, At: showTime, Seed: 1}, capture(&calls, &started)); err != nil {
		t.Fatal(err)
	}
	store.sameChecks = []domain.SameCheck{{
		Number: 1, Original: "Ada Lovelace", Duplicate: "Ada Lovlace", OriginalNomination: 1, DuplicateNomination: 2,
		Mode: mode, Proposer: grace, Answers: map[domain.MemberID]domain.Vote{}, Reactions: map[domain.MemberID]domain.Vote{},
		ProposedAt: showTime.Add(time.Minute), Status: status,
	}}
	return store, started.Opened
}

func wantCrownedByMerge(t *testing.T, store *storedGroup, final domain.FaceOffNumber, award domain.AwardMergeEffects) {
	t.Helper()
	if award.Show != 1 || len(award.Decided) != 1 || award.Decided[0] != final || !award.Completed || award.Cancelled || award.Opened != 0 {
		t.Fatalf("merging the finalists reports the decided final and the completed AwardShow, got %+v", award)
	}
	if show, _ := store.group().AwardShow(1); show.Status != domain.AwardShowCompleted || show.Champion != "Ada Lovelace" {
		t.Fatalf("the surviving Person is champion, got %+v", show)
	}
}

func TestSameCheckHandlersReportTheAwardShowTheyChanged(t *testing.T) {
	ctx := context.Background()

	answered, final := finalBetweenAliases(t, domain.SameModeVote, domain.SamePending)
	var answers int
	var answer command.AnswerSameCheckOutcome
	agree := command.AnswerSameCheck{MessageID: "message-yes", By: ada, Check: 1, Agrees: true, At: showTime.Add(time.Hour)}
	if err := (command.AnswerSameCheckHandler{Groups: answered}).Handle(ctx, agree, capture(&answers, &answer)); err != nil {
		t.Fatal(err)
	}
	if check, _ := answered.group().SameCheck(answer.Check); answer.Check != 1 || check.Status != domain.SameMerged {
		t.Fatalf("the duplicate's nominator merges, got %+v", check)
	}
	wantCrownedByMerge(t, answered, final, answer.Award)

	reacted, final := finalBetweenAliases(t, domain.SameModeVote, domain.SamePending)
	var counts int
	var counted command.CountSameCheckReactionsOutcome
	react := command.CountSameCheckReactions{Check: 1, Reactions: map[domain.MemberID]domain.Vote{ada: domain.Yes}, At: showTime.Add(time.Hour)}
	if err := (command.CountSameCheckReactionsHandler{Groups: reacted}).Handle(ctx, react, capture(&counts, &counted)); err != nil {
		t.Fatal(err)
	}
	if len(counted.Outcomes) == 0 {
		t.Fatalf("the reaction is counted, got %+v", counted)
	}
	wantCrownedByMerge(t, reacted, final, counted.Award)

	judged, final := finalBetweenAliases(t, domain.SameModeAI, domain.SameJudging)
	var finishes int
	var finished command.FinishSameCheckOutcome
	verdict := command.FinishSameCheck{Number: 1, Done: true, Same: true, Reason: "one name, two spellings", Provider: "codex", At: showTime.Add(time.Hour)}
	if err := (command.FinishSameCheckHandler{Groups: judged}).Handle(ctx, verdict, capture(&finishes, &finished)); err != nil {
		t.Fatal(err)
	}
	if check, _ := judged.group().SameCheck(finished.Check); finished.Check != 1 || check.Status != domain.SameMerged {
		t.Fatalf("the AI verdict merges, got %+v", check)
	}
	wantCrownedByMerge(t, judged, final, finished.Award)

	untouched, _ := finalBetweenAliases(t, domain.SameModeAI, domain.SameJudging)
	failed := command.FinishSameCheck{Number: 1, Done: false, At: showTime.Add(time.Hour)}
	if err := (command.FinishSameCheckHandler{Groups: untouched}).Handle(ctx, failed, capture(&finishes, &finished)); err != nil {
		t.Fatal(err)
	}
	if finished.Award.Show != 1 || finished.Award.Decided != nil || finished.Award.Completed || finished.Award.Cancelled {
		t.Fatalf("a failed check changes no FaceOff, got %+v", finished.Award)
	}
}

type storedStanding struct {
	store *storedGroup
	reads int
}

func (s *storedStanding) Standing(context.Context) (port.Standing, error) {
	s.reads++
	group := s.store.group()
	var requested []domain.AwardShowNumber
	for _, show := range group.AwardShows() {
		if show.Status == domain.AwardShowCompleted && show.ChampionMedia == domain.ChampionMediaRequested {
			requested = append(requested, show.Number)
		}
	}
	return port.Standing{ChampionMediaRequested: requested}, nil
}

type countingStore struct {
	*storedGroup
	applies int
}

func (c *countingStore) Apply(ctx context.Context, messageID string, change port.Change) error {
	c.applies++
	return c.storedGroup.Apply(ctx, messageID, change)
}

func TestClaimChampionMediaSkipsApplyWhenPendingReaderFindsNoJobs(t *testing.T) {
	store := newStore(t, domain.AwardPacingImmediate, "Ada Lovelace", "Grace Hopper")
	counted := &countingStore{storedGroup: store}
	standing := &storedStanding{store: store}
	handler := command.ClaimChampionMediaHandler{Groups: counted, Pending: standing}
	ctx := context.Background()

	jobs, err := handler.Handle(ctx)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("expected no jobs before show completes, got %+v, %v", jobs, err)
	}
	if standing.reads != 1 || counted.applies != 0 {
		t.Fatalf("empty standing must skip Groups.Apply (reads=%d applies=%d)", standing.reads, counted.applies)
	}

	var calls int
	var started domain.AwardShowStartOutcome
	if err := (command.StartAwardShowHandler{Groups: store}).Handle(ctx, command.StartAwardShow{By: ada, Kind: domain.AwardAllTime, At: showTime}, capture(&calls, &started)); err != nil {
		t.Fatal(err)
	}
	var closed domain.FaceOffCloseOutcome
	if err := (command.CloseDueFaceOffHandler{Groups: store}).Handle(ctx, command.CloseDueFaceOff{Now: showTime.Add(store.settings.FaceOffWindow), Seed: 1}, capture(&calls, &closed)); err != nil || !closed.Completed {
		t.Fatalf("expected show completion: %+v, %v", closed, err)
	}

	jobs, err = handler.Handle(ctx)
	if err != nil || len(jobs) != 1 || counted.applies != 1 {
		t.Fatalf("pending job must run Groups.Apply atomically once (jobs=%+v applies=%d err=%v)", jobs, counted.applies, err)
	}
	jobsAgain, err := handler.Handle(ctx)
	if err != nil || len(jobsAgain) != 0 || counted.applies != 1 {
		t.Fatalf("already-claimed job must skip subsequent Groups.Apply (jobs=%+v applies=%d err=%v)", jobsAgain, counted.applies, err)
	}
}

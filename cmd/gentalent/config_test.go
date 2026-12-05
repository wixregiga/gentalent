package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, dir string, change func(map[string]any)) string {
	t.Helper()
	values := map[string]any{
		"beeper_url": "http://localhost:23373",
		"chat_id":    "group-chat", "account_id": "test-account", "owner_id": alexID,
		"members": []map[string]string{
			{"id": alexID, "name": "Alex", "platform": "android"},
			{"id": blairID, "name": "Blair", "platform": "iphone"},
			{"id": caseyID, "name": "Casey", "platform": "unknown"},
		},
		"token_file":   "secret/beeper.token",
		"media_dir":    ".state/media",
		"ai_providers": []map[string]string{{"cli": "codex", "model": "test"}},
	}
	if change != nil {
		change(values)
	}
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigResolvesPathsAgainstItsFolderAndFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home"))
	cfg, err := loadConfig(writeConfig(t, dir, func(values map[string]any) {
		values["token_file"] = "~/.config/gentalent/beeper.token"
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MediaDir != filepath.Join(dir, ".state", "media") {
		t.Fatalf("B205 relative paths resolve against the config folder: %+v", cfg)
	}
	if cfg.TokenFile != filepath.Join(dir, "home", ".config", "gentalent", "beeper.token") {
		t.Fatalf("B205 ~ expands: %s", cfg.TokenFile)
	}
	if cfg.NominationsDatabase != filepath.Join(dir, ".state", "nominations.sqlite3") || cfg.MessagingDatabase != filepath.Join(dir, ".state", "messaging.sqlite3") {
		t.Fatalf("the databases default to .state beside the config: %s %s", cfg.NominationsDatabase, cfg.MessagingDatabase)
	}
	settings := cfg.settings()
	if settings.GroupOpenNominationLimit != 1 || settings.MemberOpenNominationLimit != 1 || settings.SingleMessageNominationLimit != 3 || settings.AllowRenomination {
		t.Fatalf("D8 limit defaults: %+v", settings)
	}
	if cfg.PhotoSearchWorkers != 3 || cfg.pollEvery() != 3*time.Second || cfg.PhotoLayout != "individual" || cfg.AnnounceReactionVotes {
		t.Fatalf("defaults: %+v", cfg)
	}
	if err := cfg.validateGroup(); err != nil {
		t.Fatalf("a complete config is valid: %v", err)
	}
}

func TestEveryInvalidSettingNamesItsKey(t *testing.T) {
	for _, tc := range []struct {
		key    string
		change func(map[string]any)
	}{
		{"chat_id", func(v map[string]any) { v["chat_id"] = "REPLACE_WITH_UNMERGED_CHAT_ID" }},
		{"account_id", func(v map[string]any) { delete(v, "account_id") }},
		{"owner_id", func(v map[string]any) { v["owner_id"] = "member-outsider" }},
		{"members", func(v map[string]any) { v["members"] = v["members"].([]map[string]string)[:1] }},
		{"members", func(v map[string]any) { v["members"].([]map[string]string)[1]["platform"] = "pager" }},
		{"members", func(v map[string]any) { v["members"].([]map[string]string)[2]["name"] = " " }},
		{"photo_layout", func(v map[string]any) { v["photo_layout"] = "grid" }},
		{"poll_seconds", func(v map[string]any) { v["poll_seconds"] = 0.5 }},
		{"single_message_nomination_limit is 11", func(v map[string]any) { v["single_message_nomination_limit"] = 11 }},
		{"announce_reaction_votes", func(v map[string]any) { v["announce_reaction_votes"] = "yes" }},
		{"media_dir", func(v map[string]any) { delete(v, "media_dir") }},
		{"photo_search_workers", func(v map[string]any) { v["photo_search_workers"] = 0 }},
		{"who_search_daily_limit", func(v map[string]any) { v["who_search_daily_limit"] = -1 }},
		{"ai_providers", func(v map[string]any) { v["ai_providers"] = []map[string]string{{"cli": "chatbot"}} }},
		{"ai_providers", func(v map[string]any) { delete(v, "ai_providers") }},
	} {
		t.Run(tc.key, func(t *testing.T) {
			cfg, err := loadConfig(writeConfig(t, t.TempDir(), tc.change))
			if err == nil {
				err = cfg.validateGroup()
			}
			if err == nil {
				_, err = aiPrograms(cfg, "")
			}
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("D25 want an error naming %s, got %v", tc.key, err)
			}
		})
	}
}

func TestTheExampleConfigLoadsAndRefusesItsPlaceholders(t *testing.T) {
	cfg, err := loadConfig(filepath.Join("..", "..", exampleConfig))
	if err != nil {
		t.Fatalf("init copies an example that loads: %v", err)
	}
	if err := cfg.validateGroup(); err == nil || !strings.Contains(err.Error(), "chat_id") {
		t.Fatalf("B208 the example's placeholder IDs are refused: %v", err)
	}
	if cfg.settings().GroupOpenNominationLimit != 1 || cfg.PhotoSearchWorkers != 3 || len(cfg.AIProviders) != 3 {
		t.Fatalf("the example shows the defaults: %+v", cfg)
	}
	if !cfg.SingleBangAI || !cfg.SingleBangVotes || len(cfg.LikeEmojis) != 2 || len(cfg.DislikeEmojis) != 4 ||
		cfg.SamePersonMode != "ai" || cfg.SamePersonAgreementPercent != 100 || cfg.SamePersonHours != 24 ||
		cfg.WhoNominateDelaySeconds != 30 || cfg.WhoNominateHours != 24 {
		t.Fatalf("unexpected new feature defaults in example config: %+v", cfg)
	}
}

func TestTenNominationsInOneMessageIsTheHighestLimit(t *testing.T) {
	for limit, valid := range map[int]bool{10: true, 11: false} {
		cfg, err := loadConfig(writeConfig(t, t.TempDir(), func(v map[string]any) { v["single_message_nomination_limit"] = limit }))
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.validateGroup(); (err == nil) != valid {
			t.Fatalf("Q8 single_message_nomination_limit %d: valid %v, got %v", limit, valid, err)
		}
	}
}

func TestALimitBelowOneRefusesToStartAndNamesTheSetting(t *testing.T) {
	cfg := testConfig(t)
	cfg.SingleMessageNominationLimit = 0
	_, err := openWorker(t.Context(), cfg, true, time.Now)
	if err == nil || !strings.Contains(err.Error(), "single_message_nomination_limit is 0") {
		t.Fatalf("R9 nomination-limit-not-less-than-one names the setting, got %v", err)
	}
}

func TestNameFixSettingsOutOfRangeRefuseToStartAndNameTheSetting(t *testing.T) {
	for _, tc := range []struct {
		change func(*groupConfig)
		want   string
	}{
		{func(c *groupConfig) { c.NameFixAgreementPercent = 0 }, "name_fix_agreement_percent is 0"},
		{func(c *groupConfig) { c.NameFixAgreementPercent = 101 }, "name_fix_agreement_percent is 101"},
		{func(c *groupConfig) { c.NameFixHours = 0 }, "name_fix_hours is 0"},
	} {
		cfg := testConfig(t)
		tc.change(&cfg)
		if _, err := openWorker(t.Context(), cfg, true, time.Now); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("want %q, got %v", tc.want, err)
		}
	}
}

func TestWhoSearchesDefaultToTheConfiguredDailyLimitAndZeroIsAllowed(t *testing.T) {
	cfg, err := loadConfig(filepath.Join("..", "..", exampleConfig))
	if err != nil {
		t.Fatal(err)
	}
	if limit := cfg.settings().WhoSearchDailyLimit; limit != 5 {
		t.Fatalf("the example config's who search daily limit is 5, got %d", limit)
	}
	off, err := loadConfig(writeConfig(t, t.TempDir(), func(v map[string]any) { v["who_search_daily_limit"] = 0 }))
	if err != nil {
		t.Fatal(err)
	}
	if err := off.validateMedia(); err != nil {
		t.Fatalf("a who search daily limit of 0 turns who searches off and still starts: %v", err)
	}
}

func TestNameFixesDefaultOffWithEveryMemberAndADay(t *testing.T) {
	cfg, err := loadConfig(filepath.Join("..", "..", exampleConfig))
	if err != nil {
		t.Fatal(err)
	}
	settings := cfg.settings()
	if settings.AllowNameFixes || settings.NameFixAgreementPercentage != 100 || settings.NameFixWindow != 24*time.Hour {
		t.Fatalf("name fix defaults: %+v", settings)
	}
}

func TestFlatConfigAcceptsTwoAndFourMemberRosters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		members []map[string]string
	}{
		{"two members", []map[string]string{{"id": alexID, "name": "Alex", "platform": "android"}, {"id": blairID, "name": "Blair", "platform": "iphone"}}},
		{"four members", []map[string]string{{"id": alexID, "name": "Alex", "platform": "android"}, {"id": blairID, "name": "Blair", "platform": "iphone"}, {"id": caseyID, "name": "Casey", "platform": "unknown"}, {"id": devonID, "name": "Devon", "platform": "android"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadConfig(writeConfig(t, t.TempDir(), func(v map[string]any) { v["members"] = tc.members }))
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.validateGroup(); err != nil {
				t.Fatalf("roster %s refused: %v", tc.name, err)
			}
		})
	}
}

func TestSamePersonAndEmojiAndWhoNominationConfigValidationAndOverrides(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"invalid same_person_mode", func(v map[string]any) { v["same_person_mode"] = "magic" }, "same_person_mode"},
		{"same_person_agreement_percent 0", func(v map[string]any) { v["same_person_agreement_percent"] = 0 }, "same_person_agreement_percent is 0"},
		{"same_person_agreement_percent 101", func(v map[string]any) { v["same_person_agreement_percent"] = 101 }, "same_person_agreement_percent is 101"},
		{"same_person_hours 0", func(v map[string]any) { v["same_person_hours"] = 0 }, "same_person_hours is 0"},
		{"who_nominate_delay_seconds negative", func(v map[string]any) { v["who_nominate_delay_seconds"] = -1 }, "who_nominate_delay_seconds is -1"},
		{"who_nominate_hours negative", func(v map[string]any) { v["who_nominate_hours"] = -1 }, "who_nominate_hours is -1"},
		{"blank like emoji", func(v map[string]any) { v["like_emojis"] = []string{"  "} }, "like_emojis"},
		{"overlapping emojis", func(v map[string]any) {
			v["like_emojis"] = []string{"👍"}
			v["dislike_emojis"] = []string{"👎", "👍🏻"}
		}, "cannot both contain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadConfig(writeConfig(t, t.TempDir(), tc.change))
			if err == nil {
				err = cfg.validateGroup()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}

	multiPath := writeMultiGroupConfig(t, t.TempDir(), func(v map[string]any) {
		v["single_bang_ai"] = true
		v["single_bang_votes"] = true
		v["same_person_mode"] = "ai"
		groups := v["groups"].([]map[string]any)
		groups[1]["single_bang_ai"] = false
		groups[1]["single_bang_votes"] = false
		groups[1]["same_person_mode"] = "vote"
		groups[1]["same_person_agreement_percent"] = 75
		groups[1]["same_person_hours"] = 12
		groups[1]["like_emojis"] = []string{"🔥"}
		groups[1]["who_nominate_delay_seconds"] = 45
		groups[1]["who_nominate_hours"] = 0
	})
	multiCfg, err := loadConfig(multiPath)
	if err != nil {
		t.Fatal(err)
	}
	groups, _, err := multiCfg.selectGroups("")
	if err != nil {
		t.Fatal(err)
	}
	if !groups[0].SingleBangAI || !groups[0].SingleBangVotes || groups[0].SamePersonMode != "ai" {
		t.Fatalf("group alpha should inherit top-level values: %+v", groups[0])
	}
	if groups[1].SingleBangAI || groups[1].SingleBangVotes || groups[1].SamePersonMode != "vote" ||
		groups[1].SamePersonAgreementPercent != 75 || groups[1].SamePersonHours != 12 ||
		len(groups[1].LikeEmojis) != 1 || groups[1].LikeEmojis[0] != "🔥" ||
		groups[1].WhoNominateDelaySeconds != 45 || groups[1].WhoNominateHours != 0 {
		t.Fatalf("group beta overrides not applied: %+v", groups[1])
	}
}

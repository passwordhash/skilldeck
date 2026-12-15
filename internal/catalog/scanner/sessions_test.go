package scanner

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

func TestParsePiSessionJSONL(t *testing.T) {
	lines := strings.Join([]string{
		`{"type":"session","cwd":"/Users/dev/work/app","timestamp":"2026-12-10T10:00:00Z"}`,
		`{"type":"message","timestamp":"2026-12-10T10:01:00Z","message":{"role":"user","content":"<skill name=\"go-standards\" location=\"/home/dev/.agents/skills/go-standards/SKILL.md\">run</skill>"}}`,
		`{"type":"message","timestamp":"2026-12-10T10:02:00Z","message":{"role":"assistant","content":[{"type":"toolCall","name":"read","arguments":{"path":"/home/dev/.agents/skills/db-migrations/SKILL.md"}},{"type":"toolCall","name":"subagent","arguments":{"agent":"reviewer"}}]}}`,
		`{"type":"custom","customType":"skilldeck:prompt","timestamp":"2026-12-10T10:03:00Z","data":{"slug":"release-notes"}}`,
		`not-valid-json`,
	}, "\n")

	cwd, activations, err := ParsePiSessionJSONL(strings.NewReader(lines), "/tmp/pi.jsonl")
	if err != nil {
		t.Fatalf("ParsePiSessionJSONL error = %v", err)
	}
	if cwd != "/Users/dev/work/app" {
		t.Fatalf("cwd = %q, want /Users/dev/work/app", cwd)
	}

	tests := []struct {
		name     string
		slug     string
		kind     models.EntityKind
		explicit bool
	}{
		{name: "explicit skill tag", slug: "go-standards", kind: models.EntityKindSkill, explicit: true},
		{name: "implicit read SKILL.md", slug: "db-migrations", kind: models.EntityKindSkill, explicit: false},
		{name: "subagent invocation", slug: "reviewer", kind: models.EntityKindAgent, explicit: false},
		{name: "custom bridge prompt", slug: "release-notes", kind: models.EntityKindPrompt, explicit: true},
	}

	if len(activations) != len(tests) {
		t.Fatalf("len(activations) = %d, want %d (%+v)", len(activations), len(tests), activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := activations[index]
			if got.EntitySlug != tt.slug || got.EntityKind != tt.kind || got.Explicit != tt.explicit {
				t.Fatalf("got %+v, want slug=%q kind=%q explicit=%v", got, tt.slug, tt.kind, tt.explicit)
			}
		})
	}
}

func TestParseCodexSessionJSONL(t *testing.T) {
	lines := strings.Join([]string{
		`{"type":"session_meta","timestamp":"2026-12-11T09:00:00Z","payload":{"cwd":"/Users/dev/work/codex-app"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:00:01Z","payload":{"role":"developer","content":"<skill><name>ignored-catalog</name></skill>"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:00:02Z","payload":{"role":"user","content":"# AGENTS.md instructions\nno skill here"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:01:00Z","payload":{"role":"user","content":"<skill>\n<name>api-design</name>\n<path>/home/dev/.agents/skills/api-design/SKILL.md</path>\n</skill>"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:02:00Z","payload":{"type":"custom_tool_call","input":"fs.readFileSync('/home/dev/.agents/skills/sql-perf/SKILL.md')"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:03:00Z","payload":{"type":"function_call","name":"spawn_agent","arguments":"{\"agent_type\":\"security-auditor\"}"}}`,
	}, "\n")

	cwd, activations, err := ParseCodexSessionJSONL(strings.NewReader(lines), "/tmp/codex.jsonl")
	if err != nil {
		t.Fatalf("ParseCodexSessionJSONL error = %v", err)
	}
	if cwd != "/Users/dev/work/codex-app" {
		t.Fatalf("cwd = %q, want /Users/dev/work/codex-app", cwd)
	}

	tests := []struct {
		name     string
		slug     string
		kind     models.EntityKind
		explicit bool
	}{
		{name: "explicit user skill", slug: "api-design", kind: models.EntityKindSkill, explicit: true},
		{name: "custom_tool_call implicit SKILL.md read", slug: "sql-perf", kind: models.EntityKindSkill, explicit: false},
		{name: "spawn_agent function_call", slug: "security-auditor", kind: models.EntityKindAgent, explicit: false},
	}

	if len(activations) != len(tests) {
		t.Fatalf("len(activations) = %d, want %d (%+v)", len(activations), len(tests), activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := activations[index]
			if got.EntitySlug != tt.slug || got.EntityKind != tt.kind || got.Explicit != tt.explicit {
				t.Fatalf("got %+v, want slug=%q kind=%q explicit=%v", got, tt.slug, tt.kind, tt.explicit)
			}
		})
	}
}

func TestParseAntigravityTranscriptJSONL(t *testing.T) {
	compact := strings.Join([]string{
		`{"type":"USER_INPUT","timestamp":"2026-12-12T08:00:00Z","content":"truncated...","truncated_fields":["content"]}`,
		`{"type":"PLANNER_RESPONSE","timestamp":"2026-12-12T08:01:00Z","tool_calls":[{"name":"read_file","args":{"Path":"\"/Users/dev/.agents/skills/ui-polish/SKILL.md\""}},{"name":"invoke_subagent","args":{"TypeName":"\"research\""}}]}`,
	}, "\n")
	full := strings.Join([]string{
		`{"type":"USER_INPUT","timestamp":"2026-12-12T08:00:00Z","content":"<SKILL>The user has explicitly invoked the (plan-review) skill."}`,
		`{"type":"PLANNER_RESPONSE","timestamp":"2026-12-12T08:01:00Z","tool_calls":[]}`,
	}, "\n")

	activations, err := ParseAntigravityTranscriptJSONL(
		strings.NewReader(compact),
		strings.NewReader(full),
		"/tmp/transcript.jsonl",
		"/Users/dev/work/app",
	)
	if err != nil {
		t.Fatalf("ParseAntigravityTranscriptJSONL error = %v", err)
	}

	tests := []struct {
		name     string
		slug     string
		kind     models.EntityKind
		explicit bool
	}{
		{name: "truncated USER_INPUT resolved from fullReader", slug: "plan-review", kind: models.EntityKindSkill, explicit: true},
		{name: "read_file JSON-quoted Path arg", slug: "ui-polish", kind: models.EntityKindSkill, explicit: false},
		{name: "invoke_subagent JSON-quoted TypeName arg", slug: "research", kind: models.EntityKindAgent, explicit: false},
	}

	if len(activations) != len(tests) {
		t.Fatalf("len(activations) = %d, want %d (%+v)", len(activations), len(tests), activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := activations[index]
			if got.EntitySlug != tt.slug || got.EntityKind != tt.kind || got.Explicit != tt.explicit {
				t.Fatalf("got %+v, want slug=%q kind=%q explicit=%v", got, tt.slug, tt.kind, tt.explicit)
			}
		})
	}
}

func TestSessionIndexerCacheReuseAndAggregation(t *testing.T) {
	ctx := context.Background()
	homeDir := t.TempDir()

	piFile := filepath.Join(homeDir, ".pi", "agent", "sessions", "proj", "session.jsonl")
	writeTestFile(t, piFile, `{"type":"message","timestamp":"2026-12-15T12:00:00Z","message":{"role":"user","content":"<skill name=\"go-standards\" location=\"/a/SKILL.md\">hi</skill>"}}`+"\n")

	indexer := NewSessionIndexer(nil, homeDir)
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	records, stats, err := indexer.IndexSessions(ctx, nil, since)
	if err != nil {
		t.Fatalf("IndexSessions error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(records))
	}
	stat, ok := stats["go-standards"]
	if !ok || stat.TotalRuns30d != 1 || stat.RunsByHarness[models.HarnessPi] != 1 {
		t.Fatalf("unexpected stats = %+v", stats)
	}

	cached := map[string]models.SessionFileRecord{
		records[0].FilePath: records[0],
	}
	recordsSecond, statsSecond, err := indexer.IndexSessions(ctx, cached, since)
	if err != nil {
		t.Fatalf("IndexSessions cached error = %v", err)
	}
	if len(recordsSecond) != 1 || statsSecond["go-standards"].TotalRuns30d != 1 {
		t.Fatalf("unexpected cached result: records=%+v stats=%+v", recordsSecond, statsSecond)
	}
}

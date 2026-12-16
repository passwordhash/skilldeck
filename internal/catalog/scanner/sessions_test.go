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
	ctx := context.Background()
	lines := strings.Join([]string{
		`{"type":"session","cwd":"/Users/dev/work/app","timestamp":"2026-12-10T10:00:00Z"}`,
		`{"type":"message","timestamp":"2026-12-10T10:01:00Z","message":{"role":"user","content":"<skill name=\"go-standards\" location=\"/home/dev/.agents/skills/go-standards/SKILL.md\">run</skill> <skill name=\"inline-skill\">extra</skill>"}}`,
		`{"type":"message","timestamp":"2026-12-10T10:02:00Z","message":{"role":"assistant","content":[{"type":"toolCall","name":"read","arguments":{"path":"/home/dev/.agents/skills/db-migrations/SKILL.md"}},{"type":"toolCall","name":"subagent","arguments":{"agent":"reviewer"}}]}}`,
		`{"type":"custom","customType":"skilldeck:prompt","timestamp":"2026-12-10T10:03:00Z","data":{"slug":"release-notes"}}`,
		`{"type":"custom","customType":"skilldeck:prompt","timestamp":"2026-12-10T10:04:00Z","data":{"raw":"/deploy --prod"}}`,
		`not-valid-json`,
	}, "\n")

	parsed, err := ParsePiSessionJSONL(ctx, strings.NewReader(lines), "/tmp/pi.jsonl")
	if err != nil {
		t.Fatalf("ParsePiSessionJSONL error = %v", err)
	}
	if parsed.ProjectHint != "/Users/dev/work/app" {
		t.Fatalf("ProjectHint = %q, want /Users/dev/work/app", parsed.ProjectHint)
	}

	tests := []struct {
		name     string
		slug     string
		kind     models.EntityKind
		explicit bool
	}{
		{name: "explicit skill tag with location", slug: "go-standards", kind: models.EntityKindSkill, explicit: true},
		{name: "explicit skill tag without location after tag with location", slug: "inline-skill", kind: models.EntityKindSkill, explicit: true},
		{name: "implicit read SKILL.md", slug: "db-migrations", kind: models.EntityKindSkill, explicit: false},
		{name: "subagent invocation", slug: "reviewer", kind: models.EntityKindAgent, explicit: false},
		{name: "custom bridge prompt slug", slug: "release-notes", kind: models.EntityKindPrompt, explicit: true},
		{name: "custom bridge prompt raw fallback", slug: "deploy", kind: models.EntityKindPrompt, explicit: true},
	}

	if len(parsed.Activations) != len(tests) {
		t.Fatalf("len(Activations) = %d, want %d (%+v)", len(parsed.Activations), len(tests), parsed.Activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsed.Activations[index]
			if got.EntitySlug != tt.slug || got.EntityKind != tt.kind || got.Explicit != tt.explicit {
				t.Fatalf("got %+v, want slug=%q kind=%q explicit=%v", got, tt.slug, tt.kind, tt.explicit)
			}
		})
	}
}

func TestParseCodexSessionJSONL(t *testing.T) {
	ctx := context.Background()
	lines := strings.Join([]string{
		`{"type":"session_meta","timestamp":"2026-12-11T09:00:00Z","payload":{"cwd":"/Users/dev/work/codex-app"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:00:01Z","payload":{"role":"developer","content":"<skill><name>ignored-catalog</name></skill>"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:00:02Z","payload":{"role":"user","content":"# AGENTS.md instructions\nno skill here"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:01:00Z","payload":{"role":"user","content":"<skill>\n<name>api-design</name>\n<path>/home/dev/.agents/skills/api-design/SKILL.md</path>\n</skill>"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:02:00Z","payload":{"type":"custom_tool_call","input":"fs.readFileSync('/home/dev/.agents/skills/sql-perf/SKILL.md')"}}`,
		`{"type":"response_item","timestamp":"2026-12-11T09:03:00Z","payload":{"type":"function_call","name":"spawn_agent","arguments":"{\"agent_type\":\"security-auditor\"}"}}`,
	}, "\n")

	parsed, err := ParseCodexSessionJSONL(ctx, strings.NewReader(lines), "/tmp/codex.jsonl")
	if err != nil {
		t.Fatalf("ParseCodexSessionJSONL error = %v", err)
	}
	if parsed.ProjectHint != "/Users/dev/work/codex-app" {
		t.Fatalf("ProjectHint = %q, want /Users/dev/work/codex-app", parsed.ProjectHint)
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

	if len(parsed.Activations) != len(tests) {
		t.Fatalf("len(Activations) = %d, want %d (%+v)", len(parsed.Activations), len(tests), parsed.Activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsed.Activations[index]
			if got.EntitySlug != tt.slug || got.EntityKind != tt.kind || got.Explicit != tt.explicit {
				t.Fatalf("got %+v, want slug=%q kind=%q explicit=%v", got, tt.slug, tt.kind, tt.explicit)
			}
		})
	}
}

func TestParseAntigravityTranscriptJSONL(t *testing.T) {
	ctx := context.Background()
	compact := strings.Join([]string{
		`{"step_index":1,"type":"USER_INPUT","timestamp":"2026-12-12T08:00:00Z","content":"truncated...","truncated_fields":["content"]}`,
		``,
		`{"step_index":2,"type":"PLANNER_RESPONSE","timestamp":"2026-12-12T08:01:00Z","tool_calls":[],"truncated_fields":["tool_calls"]}`,
	}, "\n")
	full := strings.Join([]string{
		``,
		`{"step_index":1,"type":"USER_INPUT","timestamp":"2026-12-12T08:00:00Z","content":"<SKILL>The user has explicitly invoked the (plan-review) skill."}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","timestamp":"2026-12-12T08:01:00Z","tool_calls":[{"name":"read_file","args":{"Path":"\"/Users/dev/.agents/skills/ui-polish/SKILL.md\""}},{"name":"invoke_subagent","args":{"TypeName":"\"research\""}}]}`,
	}, "\n")

	parsed, err := ParseAntigravityTranscriptJSONL(ctx, ParseAntigravityParams{
		Reader:        strings.NewReader(compact),
		FullReader:    strings.NewReader(full),
		FilePath:      "/tmp/transcript.jsonl",
		WorkspaceHint: "/Users/dev/work/app",
	})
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
		{name: "truncated tool_calls read_file resolved from fullReader", slug: "ui-polish", kind: models.EntityKindSkill, explicit: false},
		{name: "truncated tool_calls invoke_subagent resolved from fullReader", slug: "research", kind: models.EntityKindAgent, explicit: false},
	}

	if len(parsed.Activations) != len(tests) {
		t.Fatalf("len(Activations) = %d, want %d (%+v)", len(parsed.Activations), len(tests), parsed.Activations)
	}
	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsed.Activations[index]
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

	firstResult, err := indexer.IndexSessions(ctx, nil, since)
	if err != nil {
		t.Fatalf("IndexSessions error = %v", err)
	}
	if len(firstResult.Records) != 1 {
		t.Fatalf("len(Records) = %d, want 1", len(firstResult.Records))
	}
	stat, ok := firstResult.Stats["go-standards"]
	if !ok || stat.TotalRuns30d != 1 || stat.RunsByHarness[models.HarnessPi] != 1 {
		t.Fatalf("unexpected stats = %+v", firstResult.Stats)
	}

	cached := map[string]models.SessionFileRecord{
		firstResult.Records[0].FilePath: firstResult.Records[0],
	}
	secondResult, err := indexer.IndexSessions(ctx, cached, since)
	if err != nil {
		t.Fatalf("IndexSessions cached error = %v", err)
	}
	if len(secondResult.Records) != 1 || secondResult.Stats["go-standards"].TotalRuns30d != 1 {
		t.Fatalf("unexpected cached result: %+v", secondResult)
	}
}

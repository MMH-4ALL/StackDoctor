package detectors

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/MMH-4ALL/StackDoctor/pkg/diagnostic"
)

type npmProbe struct {
	fakeTools
	calls int
}

func (p *npmProbe) Probe(ctx context.Context, name string) diagnostic.Tool {
	tool := p.fakeTools.Probe(ctx, name)
	if name == "npm" {
		p.calls++
		if tool.Available && tool.Version == "" {
			tool.Problem = "found; version probe skipped for a shell wrapper"
		}
	}
	return tool
}

func TestNpmEngine(t *testing.T) {
	for _, tc := range []struct {
		name string
		rule string
		want diagnostic.Severity
	}{
		{"matches", ">=10 <11", diagnostic.Pass},
		{"too old", "^11.0.0", diagnostic.Error},
		{"unsupported", ">=<", diagnostic.Warning},
		{"unsafe", "private-input", diagnostic.Warning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := fixtures(t, map[string]string{"package.json": `{"packageManager":"npm@10.8.0","engines":{"npm":"` + tc.rule + `","node":">=22"}}`})
			probe := &npmProbe{fakeTools: c.Tools.(fakeTools)}
			c.Tools = probe
			got := Node{}.Detect(context.Background(), c)
			if probe.calls != 1 {
				t.Fatalf("expected one npm probe, got %d", probe.calls)
			}
			if !has(got, "node.manager.engines.npm", tc.want) || !has(got, "node.manager.version", diagnostic.Pass) || !has(got, "node.version.engines", diagnostic.Pass) {
				t.Fatalf("unexpected findings: %+v", got)
			}
			seen := map[string]bool{}
			for _, f := range got {
				if seen[f.ID] {
					t.Fatalf("duplicate ID %q", f.ID)
				}
				seen[f.ID] = true
			}
			b, err := json.Marshal(got)
			if err != nil || strings.Contains(string(b), "private-input") {
				t.Fatal("expected serializable findings without unsafe input")
			}
		})
	}
}

func TestSkipNpmEngine(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tools     fakeTools
		lock      string
		managerID string
		severity  diagnostic.Severity
	}{
		{"Windows wrapper", fakeTools{"npm": ""}, "", "node.manager.unknown", diagnostic.Warning},
		{"missing", fakeTools{}, "", "node.manager.missing", diagnostic.Error},
		{"different manager", fakeTools{"pnpm": "9.0.0"}, "pnpm-lock.yaml", "node.manager.available", diagnostic.Pass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"package.json": `{"engines":{"npm":">=10"}}`}
			if tc.lock != "" {
				files[tc.lock] = ""
			}
			c, _ := fixtures(t, files)
			c.Tools = &npmProbe{fakeTools: tc.tools}
			got := Node{}.Detect(context.Background(), c)
			if !has(got, tc.managerID, tc.severity) {
				t.Fatalf("missing manager status: %+v", got)
			}
			for _, f := range got {
				if f.ID == "node.manager.unknown" && !strings.Contains(f.Detail, "shell wrapper") {
					t.Fatal("missing reason for unverified npm version")
				}
				if f.ID == "node.manager.engines.npm" {
					t.Fatalf("unexpected npm comparison: %+v", f)
				}
			}
		})
	}
}

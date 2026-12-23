package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposePRFlagsThenRender(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	out, errText, err := run(t, dir, "compose", "pr",
		"--from", "dev",
		"--into", "main",
		"--pattern", "<type>/<short-name>",
		"--type", "ship",
		"--type", "revert",
		"--section", "Summary",
		"--section", "Risk",
		"--constraint", "no force push",
	)
	if err != nil {
		t.Fatalf("compose pr: %v\n%s", err, errText)
	}
	if !strings.Contains(out, "wrote .archio/pr.yaml") {
		t.Fatalf("stdout: %s", out)
	}
	body, err := os.ReadFile(filepath.Join(dir, ".archio", "pr.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, part := range []string{"from: dev", "into: main", "ship", "revert", "Summary", "Risk", "no force push"} {
		if !strings.Contains(text, part) {
			t.Fatalf("yaml missing %q:\n%s", part, text)
		}
	}
	if strings.Contains(text, "feat") || strings.Contains(text, "Diagram") {
		t.Fatalf("yaml kept a fixed value:\n%s", text)
	}
	rendered, _, err := run(t, dir, "compose", "render", "pr")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "wrote archio.pr.md") {
		t.Fatalf("stdout: %s", rendered)
	}
	md, err := os.ReadFile(filepath.Join(dir, "archio.pr.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(md)
	for _, heading := range []string{"## Branch", "## Summary", "## Risk", "## Constraints"} {
		if !strings.Contains(page, heading) {
			t.Fatalf("markdown missing %s:\n%s", heading, page)
		}
	}
	if strings.Contains(page, "## Diagram") || strings.Contains(page, "## NOTES") {
		t.Fatalf("markdown kept a fixed section:\n%s", page)
	}
	// The seeded example headings are gone. Health follows the yaml.
	health, _, err := run(t, dir, "health")
	if err == nil {
		t.Fatal("other protocol files are still missing")
	}
	if strings.Contains(health, "missing section pr:") {
		t.Fatalf("pr sections did not follow the yaml:\n%s", health)
	}
	if !strings.Contains(health, "section pr: Summary ok") || !strings.Contains(health, "section pr: Risk ok") {
		t.Fatalf("health:\n%s", health)
	}
}

func TestComposePRPrompts(t *testing.T) {
	dir := t.TempDir()
	root.SetIn(strings.NewReader(strings.Join([]string{
		"dev",
		"main",
		"work/<name>",
		"alpha, beta",
		"Story",
		"",
	}, "\n") + "\n"))
	t.Cleanup(func() { root.SetIn(nil) })
	out, errText, err := run(t, dir, "compose", "pr")
	if err != nil {
		t.Fatalf("err=%v stderr=%s stdout=%s", err, errText, out)
	}
	body, err := os.ReadFile(filepath.Join(dir, ".archio", "pr.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "alpha") || !strings.Contains(text, "Story") || strings.Contains(text, "constraints:") {
		t.Fatalf("yaml:\n%s", text)
	}
}

func TestComposePREnterUsesDefaults(t *testing.T) {
	dir := t.TempDir()
	root.SetIn(strings.NewReader("\n\n\n\n\n\n"))
	t.Cleanup(func() { root.SetIn(nil) })
	out, errText, err := run(t, dir, "compose", "pr")
	if err != nil {
		t.Fatalf("err=%v stderr=%s stdout=%s", err, errText, out)
	}
	body, err := os.ReadFile(filepath.Join(dir, ".archio", "pr.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, part := range []string{"from: main", "into: main", "{type}/{ticket-id}-{slug}", "feat", "fix", "chore", "What", "Diagram", "NOTES"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in:\n%s", part, text)
		}
	}
	if strings.Contains(text, "constraints:") {
		t.Fatalf("empty constraints were stored:\n%s", text)
	}
}

func TestComposeTicketEnterUsesDefaults(t *testing.T) {
	dir := t.TempDir()
	root.SetIn(strings.NewReader("\n\n"))
	t.Cleanup(func() { root.SetIn(nil) })
	if _, errText, err := run(t, dir, "compose", "ticket"); err != nil {
		t.Fatalf("err=%v stderr=%s", err, errText)
	}
	body, err := os.ReadFile(filepath.Join(dir, ".archio", "ticket.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "Backlog -> Build") || !strings.Contains(text, "Build -> Done") {
		t.Fatalf("yaml:\n%s", text)
	}
	if strings.Contains(text, "constraints:") {
		t.Fatalf("empty constraints were stored:\n%s", text)
	}
}

func TestComposeTicketAndRender(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "compose", "ticket",
		"--movement", "Backlog -> Build",
		"--movement", "Build -> Done",
		"--constraint", "a card moves only along these rows",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "wrote .archio/ticket.yaml") {
		t.Fatalf("stdout: %s", out)
	}
	rendered, _, err := run(t, dir, "compose", "render", "ticket")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "wrote archio.ticket.md") {
		t.Fatalf("stdout: %s", rendered)
	}
	md, err := os.ReadFile(filepath.Join(dir, "archio.ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(md)
	if !strings.Contains(page, "Backlog -> Build") || !strings.Contains(page, "## Movements") {
		t.Fatalf("markdown:\n%s", page)
	}
	yaml, err := os.ReadFile(filepath.Join(dir, ".archio", "project.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(yaml), "ticket: archio.ticket.md") {
		t.Fatalf("project.yaml:\n%s", yaml)
	}
}

func TestComposeRenderMissing(t *testing.T) {
	dir := t.TempDir()
	_, errText, err := run(t, dir, "compose", "render", "pr")
	if err == nil || !strings.Contains(errText, "missing .archio/pr.yaml") {
		t.Fatalf("err=%v stderr=%s", err, errText)
	}
}

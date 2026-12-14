package main

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedSkillsYAMLFrontmatter(t *testing.T) {
	checked := 0
	err := fs.WalkDir(agentsAssets, ".agents/skills", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Base(path) != "SKILL.md" {
			return nil
		}
		checked++
		raw, err := fs.ReadFile(agentsAssets, path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
			t.Errorf("%s: missing YAML frontmatter opening ---", path)
			return nil
		}
		endIdx := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				endIdx = i
				break
			}
		}
		if endIdx == -1 {
			t.Errorf("%s: missing YAML frontmatter closing ---", path)
			return nil
		}
		for i := 1; i < endIdx; i++ {
			line := lines[i]
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trimmed, "-") {
				continue
			}
			_, val, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v := strings.TrimSpace(val)
			if v == "" || v == ">" || v == "|" || v == ">-" || v == "|-" {
				continue
			}
			if (strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`)) || (strings.HasPrefix(v, `'`) && strings.HasSuffix(v, `'`)) {
				continue
			}
			// Fail on unquoted colons inside scalar YAML values (e.g. ": " or "http:" unquoted).
			if strings.Contains(v, ": ") || strings.HasSuffix(v, ":") {
				t.Errorf("%s:%d: unquoted colon in YAML scalar value: %q", path, i+1, line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir failed: %v", err)
	}
	if checked == 0 {
		t.Fatalf("expected embedded .agents/skills/*/SKILL.md files, found 0")
	}
}

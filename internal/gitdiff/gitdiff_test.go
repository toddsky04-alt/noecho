package gitdiff

import (
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestStatefulGitDiffAndNoiseCollapse(t *testing.T) {
	st := &store.SessionState{
		Workspace: "/repo",
		SessionID: "diff-test",
		Commands:  make(map[string]*store.CommandHistory),
		Files:     make(map[string]*store.FileSnapshot),
		Drill:     make(map[string]store.DrillEntry),
	}

	raw1 := strings.Join([]string{
		"diff --git a/src/auth.go b/src/auth.go",
		"index 1111111..2222222 100644",
		"--- a/src/auth.go",
		"+++ b/src/auth.go",
		"@@ -10,4 +10,5 @@ func Verify(tok string) bool {",
		" \tif tok == \"\" {",
		" \t\treturn false",
		" \t}",
		"+\treturn checkSig(tok)",
		" }",
		"diff --git a/package-lock.json b/package-lock.json",
		"index 3333333..4444444 100644",
		"--- a/package-lock.json",
		"+++ b/package-lock.json",
		"@@ -1,3 +1,50 @@",
		strings.Repeat("+  \"resolved\": \"https://registry.npmjs.org/pkg/-/pkg-1.0.0.tgz\",\n", 40),
	}, "\n")

	// Turn 1: auth.go shown, package-lock.json collapsed as noise!
	r1 := ProcessRaw(st, raw1, Options{})
	if r1.FilesNoise != 1 || r1.FilesNew != 1 {
		t.Fatalf("expected 1 new + 1 noise, got new=%d noise=%d", r1.FilesNew, r1.FilesNoise)
	}
	if !strings.Contains(r1.Output, "COLLAPSED NOISE (1") || !strings.Contains(r1.Output, "package-lock.json") {
		t.Fatalf("expected lockfile collapse:\n%s", r1.Output)
	}
	if !strings.Contains(r1.Output, "checkSig(tok)") {
		t.Fatalf("expected auth.go hunk shown:\n%s", r1.Output)
	}

	// Turn 2: auth.go unchanged, new file src/api.go edited -> auth.go echoed & omitted!
	raw2 := raw1 + "\n" + strings.Join([]string{
		"diff --git a/src/api.go b/src/api.go",
		"index 5555555..6666666 100644",
		"--- a/src/api.go",
		"+++ b/src/api.go",
		"@@ -1,2 +1,3 @@",
		" package api",
		"+const Version = 2",
	}, "\n")

	r2 := ProcessRaw(st, raw2, Options{})
	if r2.FilesEchoed != 1 || r2.FilesNew != 1 || r2.FilesNoise != 1 {
		t.Fatalf("expected 1 echoed + 1 new + 1 noise, got echoed=%d new=%d noise=%d", r2.FilesEchoed, r2.FilesNew, r2.FilesNoise)
	}
	if !strings.Contains(r2.Output, "UNCHANGED SINCE LAST DIFF (=1") || !strings.Contains(r2.Output, "const Version = 2") {
		t.Fatalf("unexpected turn 2 diff output:\n%s", r2.Output)
	}
	if strings.Contains(r2.Output, "checkSig(tok)") {
		t.Fatalf("already-seen auth.go hunk should have been omitted:\n%s", r2.Output)
	}
}

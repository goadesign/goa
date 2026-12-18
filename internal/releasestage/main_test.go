package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStageRelease stages exact output paths, including file deletions and
// new checksums. Stray files stop staging even next to a generated file.
func TestStageRelease(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind     string
		tracked  map[string]string
		updates  map[string]string
		removed  []string
		stray    string
		expected []string
	}{
		{
			kind:     "goa",
			tracked:  map[string]string{"README.md": "old", "pkg/version.go": "old"},
			updates:  map[string]string{"README.md": "new", "pkg/version.go": "new"},
			stray:    "pkg/unrelated.go",
			expected: []string{"README.md", "pkg/version.go"},
		},
		{
			kind: "companion",
			tracked: map[string]string{
				"sample/go.mod": "old", "go.work": "workspace", "sample/gen/goa.json": "old",
				"sample/gen/schema[0].json": "old", "sample/gen/obsolete.go": "generated",
			},
			updates: map[string]string{
				"sample/go.mod": "new", "sample/go.sum": "checksum", "go.work.sum": "workspace checksum",
				"sample/gen/goa.json": "new", "sample/gen/schema[0].json": "new",
			},
			removed: []string{"sample/gen/obsolete.go"},
			stray:   "sample/gen/unknown.go",
			expected: []string{
				"sample/go.mod", "sample/go.sum", "go.work.sum", "sample/gen/goa.json",
				"sample/gen/schema[0].json", "sample/gen/obsolete.go",
			},
		},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			repo := t.TempDir()
			runGit := func(args ...string) string {
				t.Helper()
				output, err := git(t.Context(), repo, args...)
				require.NoError(t, err)
				return string(output)
			}
			runGit("init", "--quiet")
			writeFiles(t, repo, tc.tracked)
			runGit(append([]string{"--literal-pathspecs", "add", "--"}, slices.Sorted(maps.Keys(tc.tracked))...)...)
			runGit("-c", "user.name=Release Fixture", "-c", "user.email=release@example.test", "commit", "-qm", "Starting release files")
			writeFiles(t, repo, tc.updates)
			for _, name := range tc.removed {
				require.NoError(t, os.Remove(filepath.Join(repo, name)))
			}
			writeFiles(t, repo, map[string]string{tc.stray: "unexpected"})
			require.ErrorContains(t, stageRelease(t.Context(), tc.kind, repo), tc.stray)
			assert.Empty(t, runGit("diff", "--cached", "--name-only"))
			require.NoError(t, os.Remove(filepath.Join(repo, tc.stray)))
			require.NoError(t, stageRelease(t.Context(), tc.kind, repo))
			staged := runGit("diff", "--cached", "--name-only")
			assert.ElementsMatch(t, tc.expected, strings.Fields(staged))
			require.ErrorContains(t, stageRelease(t.Context(), tc.kind, repo), "staged release paths")
			assert.Equal(t, staged, runGit("diff", "--cached", "--name-only"))
		})
	}
}

// writeFiles creates only the named files in the test's repository.
func writeFiles(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		filename := filepath.Join(repo, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(filename), 0o700))
		require.NoError(t, os.WriteFile(filename, []byte(text), 0o600))
	}
}

// Command releasestage checks and stages the exact outputs of a stable Goa release.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: releasestage <goa|companion> <repository>")
		os.Exit(2)
	}
	if err := stageRelease(context.Background(), os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// stageRelease checks the entire worktree before adding any exact paths.
// A staged change, unexpected file, or nonregular output stops the release.
func stageRelease(ctx context.Context, kind, repo string) error {
	var allowed map[string]bool
	switch kind {
	case "goa":
		allowed = map[string]bool{
			"README.md": true, "pkg/version.go": true, "go.mod": true, "go.sum": true,
			"jsonrpc/integration_tests/go.mod": true, "jsonrpc/integration_tests/go.sum": true,
		}
	case "companion":
		tracked, err := git(ctx, repo, "ls-files", "-z")
		if err != nil {
			return err
		}
		allowed = companionOutputs(bytes.Split(bytes.TrimSuffix(tracked, []byte{0}), []byte{0}))
	default:
		return fmt.Errorf("unknown release repository kind %q", kind)
	}

	status, err := git(ctx, repo, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return err
	}
	if len(status) == 0 {
		return errors.New("no release files changed")
	}
	var paths bytes.Buffer
	var unexpected []string
	for _, record := range bytes.Split(bytes.TrimSuffix(status, []byte{0}), []byte{0}) {
		if len(record) < 4 || record[2] != ' ' {
			return errors.New("Git returned an invalid release status entry")
		}
		state, name := string(record[:2]), string(record[3:])
		if !allowed[name] || (state != " M" && state != " D" && state != "??") {
			unexpected = append(unexpected, name)
			continue
		}
		if state != " D" {
			info, err := os.Lstat(filepath.Join(repo, filepath.FromSlash(name)))
			if err != nil {
				return fmt.Errorf("inspect release output %q: %w", name, err)
			}
			if !info.Mode().IsRegular() {
				unexpected = append(unexpected, name)
				continue
			}
		}
		paths.WriteString(name)
		paths.WriteByte(0)
	}
	if len(unexpected) != 0 {
		return fmt.Errorf("unexpected or staged release paths in %s: %q", repo, unexpected)
	}
	cmd := exec.CommandContext(ctx, "git", "--literal-pathspecs", "add", "--pathspec-from-file=-", "--pathspec-file-nul")
	cmd.Dir = repo
	cmd.Stdin = &paths
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("stage release outputs: %w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}

// companionOutputs admits tracked module and workspace manifests, their exact
// checksum paths, and tracked files owned by a Goa-generated tree. A new
// generated path needs review and tracking during release preparation.
func companionOutputs(tracked [][]byte) map[string]bool {
	allowed := make(map[string]bool)
	generated := make(map[string]bool)
	for _, raw := range tracked {
		name := string(raw)
		switch path.Base(name) {
		case "go.mod":
			allowed[name] = true
			allowed[path.Join(path.Dir(name), "go.sum")] = true
		case "go.work":
			allowed[name] = true
			allowed[name+".sum"] = true
		case "goa.json":
			parent := path.Dir(name)
			if path.Base(parent) == "gen" {
				generated[parent] = true
			}
		}
	}
	for _, raw := range tracked {
		name := string(raw)
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if generated[dir] {
				allowed[name] = true
				break
			}
		}
	}
	return allowed
}

// git reads the release repository without inheriting interactive stdin.
func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(stderr.Bytes()))
	}
	return output, nil
}

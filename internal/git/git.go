package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Ref describes a single git reference (branch or tag).
type Ref struct {
	Name   string // short name, e.g. "main" or "v1.2.0"
	Full   string // full ref, e.g. "refs/heads/main"
	Commit string // resolved commit SHA
	Kind   string // "branch" or "tag"
}

// Repo wraps git command execution against a single repository path.
type Repo struct {
	path string
}

// Open validates that path contains a git repository.
func Open(ctx context.Context, path string) (*Repo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	r := &Repo{path: abs}
	if _, err := r.run(ctx, "rev-parse", "--git-dir"); err != nil {
		return nil, fmt.Errorf("%s is not a git repository: %w", abs, err)
	}
	return r, nil
}

// Branches returns all local branches.
func (r *Repo) Branches(ctx context.Context) ([]Ref, error) {
	return r.refs(ctx, "refs/heads", "branch")
}

// Tags returns all tags.
func (r *Repo) Tags(ctx context.Context) ([]Ref, error) {
	return r.refs(ctx, "refs/tags", "tag")
}

func (r *Repo) refs(ctx context.Context, pattern, kind string) ([]Ref, error) {
	out, err := r.run(ctx, "for-each-ref",
		"--format=%(refname)%09%(objectname)%09%(refname:short)", pattern)
	if err != nil {
		return nil, err
	}
	var refs []Ref
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) != 3 {
			continue
		}
		refs = append(refs, Ref{
			Full:   parts[0],
			Commit: parts[1],
			Name:   parts[2],
			Kind:   kind,
		})
	}
	return refs, sc.Err()
}

// Bundle writes a verifiable git bundle containing all branches and tags to
// dest. A bundle is a single self-contained file that preserves full history,
// which makes it ideal for archival. The repository is never modified and no
// refs are ever deleted.
func (r *Repo) Bundle(ctx context.Context, dest string) error {
	// --all captures every branch and tag without altering the repo.
	if _, err := r.run(ctx, "bundle", "create", dest, "--all"); err != nil {
		return err
	}
	// Verify integrity before we hand it off for upload.
	if _, err := r.run(ctx, "bundle", "verify", dest); err != nil {
		return fmt.Errorf("bundle verification failed: %w", err)
	}
	return nil
}

func (r *Repo) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.path}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.Bytes(), nil
}

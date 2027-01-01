//go:build !windows

package script

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type releaseFixture struct {
	repo string
	log  string
	env  []string
}

func newReleaseFixture(t *testing.T) *releaseFixture {
	t.Helper()
	for _, name := range []string{"bash", "git", "tar", "zip"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is required: %v", name, err)
		}
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{repo, bin, filepath.Join(repo, "script")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"release", "version.sh"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(repo, "script", name), string(data), 0o755)
	}
	write(filepath.Join(repo, "version"), "1.2.3 7\n", 0o644)
	write(filepath.Join(repo, ".gitignore"), "/dist/\n", 0o644)
	write(filepath.Join(bin, "git"), fmt.Sprintf(`#!/bin/sh
if [ "$1" = push ]; then
  printf 'push\n' >> "$MOCK_LOG"
  if [ "${MOCK_FAIL_PUSH:-0}" = 1 ]; then exit 1; fi
  exit 0
fi
exec %q "$@"
`, gitPath), 0o755)
	write(filepath.Join(bin, "gh"), `#!/bin/sh
printf 'gh' >> "$MOCK_LOG"
printf ' [%s]' "$@" >> "$MOCK_LOG"
printf '\n' >> "$MOCK_LOG"
`, 0o755)
	write(filepath.Join(bin, "go"), `#!/bin/sh
case "$1" in
  list) printf 'example.com/app\n' ;;
  test)
    if [ "${MOCK_MUTATE_TEST:-0}" = 1 ]; then printf x > changed-during-test; fi
    ;;
  build)
    if [ "${MOCK_FAIL_BUILD:-0}" = 1 ]; then exit 31; fi
    shift
    while [ "$#" -gt 0 ]; do
      case "$1" in
        -o) output=$2; shift 2 ;;
        -ldflags) flags=$2; shift 2 ;;
        *) shift ;;
      esac
    done
    printf 'target=%s/%s cgo=%s flags=%s\n' "$GOOS" "$GOARCH" "$CGO_ENABLED" "$flags" > "$output"
    ;;
  *) exit 1 ;;
esac
`, 0o755)
	f := &releaseFixture{
		repo: repo,
		log:  filepath.Join(root, "commands.log"),
		env: append(os.Environ(),
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"HOME="+root,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GITHUB_REPOSITORY=example/app",
			"BINARY_NAME=",
			"OUTPUT_DIR=",
			"MOCK_LOG="+filepath.Join(root, "commands.log"),
			"MOCK_MUTATE_TEST=0",
			"MOCK_FAIL_BUILD=0",
			"MOCK_FAIL_PUSH=0",
		),
	}
	f.git(t, "init", "-q")
	f.git(t, "config", "user.name", "Release Test")
	f.git(t, "config", "user.email", "release-test@example.invalid")
	f.git(t, "add", ".")
	f.git(t, "commit", "-qm", "Initial")
	return f
}

func (f *releaseFixture) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = f.repo
	cmd.Env = f.env
	return cmd
}

func (f *releaseFixture) git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := f.command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *releaseFixture) release(t *testing.T, extraEnv ...string) (string, error) {
	t.Helper()
	cmd := f.command("bash", "script/release")
	cmd.Env = append(cmd.Env, extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (f *releaseFixture) checkUnlocked(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.repo, ".git", "autotyper-release.lock")); !os.IsNotExist(err) {
		t.Errorf("release lock still exists: %v", err)
	}
}

func TestReleasePublishesVersionedArchives(t *testing.T) {
	f := newReleaseFixture(t)
	out, err := f.release(t)
	if err != nil {
		t.Fatalf("release failed: %v\n%s", err, out)
	}
	f.checkUnlocked(t)
	if got := f.git(t, "show", "v1.2.3:version"); got != "1.2.3 8" {
		t.Errorf("tagged version = %q", got)
	}
	if got := f.git(t, "status", "--porcelain"); got != "" {
		t.Errorf("worktree changed: %s", got)
	}
	archives, err := filepath.Glob(filepath.Join(f.repo, "dist", "app-*"))
	if err != nil || len(archives) != 11 {
		t.Fatalf("archives = %v, error %v; want 11", archives, err)
	}
	for _, tc := range []struct {
		path, target, binary string
	}{
		{"app-linux-amd64-1.2.3.tgz", "linux/amd64", "app"},
		{"app-windows-arm64-1.2.3.zip", "windows/arm64", "app.exe"},
	} {
		path := filepath.Join(f.repo, "dist", tc.path)
		var name string
		var data []byte
		if strings.HasSuffix(path, ".zip") {
			z, err := zip.OpenReader(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(z.File) != 1 {
				t.Fatalf("%s has %d files", path, len(z.File))
			}
			name = z.File[0].Name
			r, err := z.File[0].Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err = io.ReadAll(r)
			r.Close()
			z.Close()
			if err != nil {
				t.Fatal(err)
			}
		} else {
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			gz, err := gzip.NewReader(file)
			if err != nil {
				t.Fatal(err)
			}
			tr := tar.NewReader(gz)
			header, err := tr.Next()
			if err != nil {
				t.Fatal(err)
			}
			name = header.Name
			data, err = io.ReadAll(tr)
			gz.Close()
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if name != tc.binary || !strings.Contains(string(data), "target="+tc.target+" cgo=0") ||
			!strings.Contains(string(data), "-X example.com/app/cmd.version=1.2.3") ||
			!strings.Contains(string(data), "-X example.com/app/cmd.buildNumber=8") {
			t.Errorf("%s: binary %q, content %q", tc.path, name, data)
		}
	}
	log, err := os.ReadFile(f.log)
	if err != nil || !strings.Contains(string(log), "push\n") ||
		!strings.Contains(string(log), "gh [release] [create] [v1.2.3]") ||
		!strings.Contains(string(log), "[--repo] [example/app]") {
		t.Errorf("unexpected publication log: %q, %v", log, err)
	}
}

func TestReleaseStopsBeforeCommit(t *testing.T) {
	tests := []struct {
		name, want string
		setup      func(*testing.T, *releaseFixture) []string
	}{
		{"dirty worktree", "clean Git worktree", func(t *testing.T, f *releaseFixture) []string {
			writeTestFile(t, filepath.Join(f.repo, "untracked"), "change", 0o644)
			return nil
		}},
		{"existing tag", "already exists", func(t *testing.T, f *releaseFixture) []string {
			f.git(t, "tag", "v1.2.3")
			return nil
		}},
		{"invalid version", "invalid version file", func(t *testing.T, f *releaseFixture) []string {
			writeTestFile(t, filepath.Join(f.repo, "version"), "1.2.3 09\n", 0o644)
			return nil
		}},
		{"test changes worktree", "worktree changed during tests", func(t *testing.T, f *releaseFixture) []string {
			return []string{"MOCK_MUTATE_TEST=1"}
		}},
		{"existing archive", "archive already exists", func(t *testing.T, f *releaseFixture) []string {
			if err := os.Mkdir(filepath.Join(f.repo, "dist"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(f.repo, "dist", "app-linux-amd64-1.2.3.tgz"), "keep", 0o644)
			return nil
		}},
		{"unignored output", "must be Git-ignored", func(t *testing.T, f *releaseFixture) []string {
			return []string{"OUTPUT_DIR=" + filepath.Join(f.repo, "output")}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReleaseFixture(t)
			head := f.git(t, "rev-parse", "HEAD")
			env := tt.setup(t, f)
			out, err := f.release(t, env...)
			if err == nil || !strings.Contains(out, tt.want) {
				t.Fatalf("release error = %v, output = %q; want %q", err, out, tt.want)
			}
			if got := f.git(t, "rev-parse", "HEAD"); got != head {
				t.Errorf("unexpected release commit: %s", got)
			}
			if tt.name == "existing archive" {
				data, err := os.ReadFile(filepath.Join(f.repo, "dist", "app-linux-amd64-1.2.3.tgz"))
				if err != nil || string(data) != "keep" {
					t.Errorf("existing archive changed: %q, %v", data, err)
				}
			}
			f.checkUnlocked(t)
		})
	}
}

func TestReleaseUsesExternalOutput(t *testing.T) {
	f := newReleaseFixture(t)
	outputDir := filepath.Join(t.TempDir(), "archives")
	out, err := f.release(t, "OUTPUT_DIR="+outputDir, "BINARY_NAME=custom", "GITHUB_REPOSITORY=other/project")
	if err != nil {
		t.Fatalf("release failed: %v\n%s", err, out)
	}
	archives, err := filepath.Glob(filepath.Join(outputDir, "custom-*"))
	if err != nil || len(archives) != 11 {
		t.Errorf("archives = %v, error %v; want 11", archives, err)
	}
	log, err := os.ReadFile(f.log)
	if err != nil || !strings.Contains(string(log), "[--repo] [other/project]") {
		t.Errorf("unexpected publication log: %q, %v", log, err)
	}
	f.checkUnlocked(t)
}

func TestReleaseDoesNotRemoveAnotherLock(t *testing.T) {
	f := newReleaseFixture(t)
	lock := filepath.Join(f.repo, ".git", "autotyper-release.lock")
	if err := os.Mkdir(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := f.release(t)
	if err == nil || !strings.Contains(out, "could not acquire release lock") {
		t.Fatalf("release error = %v, output = %q", err, out)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("another release's lock was removed: %v", err)
	}
}

func TestReleaseBuildFailureLeavesNoTag(t *testing.T) {
	f := newReleaseFixture(t)
	out, err := f.release(t, "MOCK_FAIL_BUILD=1")
	if err == nil || !strings.Contains(out, "Building darwin/amd64") {
		t.Fatalf("release error = %v, output = %q", err, out)
	}
	if got := f.git(t, "show", "HEAD:version"); got != "1.2.3 8" {
		t.Errorf("release commit version = %q", got)
	}
	if got := f.git(t, "tag", "--list"); got != "" {
		t.Errorf("unexpected tag: %q", got)
	}
	f.checkUnlocked(t)
	staging, err := filepath.Glob(filepath.Join(f.repo, "dist", ".release.*"))
	if err != nil || len(staging) != 0 {
		t.Errorf("staging directories remain: %v, %v", staging, err)
	}
}

func TestReleasePushFailureDoesNotPublish(t *testing.T) {
	f := newReleaseFixture(t)
	out, err := f.release(t, "MOCK_FAIL_PUSH=1")
	if err == nil || !strings.Contains(out, "Creating Git tag v1.2.3") {
		t.Fatalf("release error = %v, output = %q", err, out)
	}
	if got := f.git(t, "tag", "--list"); got != "v1.2.3" {
		t.Errorf("local tag = %q, want v1.2.3", got)
	}
	log, err := os.ReadFile(f.log)
	if err != nil || strings.Contains(string(log), "gh [release]") {
		t.Errorf("unexpected publication log: %q, %v", log, err)
	}
	f.checkUnlocked(t)
}

func TestReleaseCommitHookCannotChangeVersion(t *testing.T) {
	f := newReleaseFixture(t)
	writeTestFile(t, filepath.Join(f.repo, ".git", "hooks", "pre-commit"), "#!/bin/sh\nprintf '9.9.9 1\\n' > version\n", 0o755)
	out, err := f.release(t)
	if err == nil || !strings.Contains(out, "version file does not match") {
		t.Fatalf("release error = %v, output = %q", err, out)
	}
	if got := f.git(t, "tag", "--list"); got != "" {
		t.Errorf("unexpected tag: %q", got)
	}
	f.checkUnlocked(t)
}

func writeTestFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

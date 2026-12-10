package analyzer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
)

const sampleBody = "0123456789abcdefghij" // 20 bytes

func groupPaths(groups []DuplicateGroup) [][]string {
	out := make([][]string, 0, len(groups))
	for _, group := range groups {
		paths := make([]string, 0, len(group.Files))
		for _, file := range group.Files {
			paths = append(paths, file.RelPath)
		}
		sort.Strings(paths)
		out = append(out, paths)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.Join(out[i], ",") < strings.Join(out[j], ",")
	})
	return out
}

func hasGroup(groups []DuplicateGroup, want ...string) bool {
	sort.Strings(want)
	for _, paths := range groupPaths(groups) {
		if strings.Join(paths, ",") == strings.Join(want, ",") {
			return true
		}
	}
	return false
}

func runDuplicates(t *testing.T, root string, options DuplicateOptions) DuplicateResult {
	t.Helper()
	options.Root = root
	result, err := FindDuplicates(context.Background(), options)
	if err != nil {
		t.Fatalf("FindDuplicates: %v", err)
	}
	return result
}

func TestFindDuplicatesSizeSamples(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "same-prefix.bin"), "0123456789abcdefghXX")
	writeTestFile(t, filepath.Join(root, "same-edges.bin"), "0123-different--ghij")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy:   DuplicateBySizeSamples,
		SampleSize: 4,
		MinSize:    1,
	})

	if !hasGroup(result.Groups, "a.bin", "b.bin", "same-edges.bin") {
		t.Fatalf("size-sample group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "same-prefix.bin") {
		t.Fatalf("size-sample grouped a file whose last bytes differ: %+v", groupPaths(result.Groups))
	}
	if result.Files != 4 || result.Candidates != 4 {
		t.Fatalf("counts = files %d candidates %d, want 4 and 4", result.Files, result.Candidates)
	}
}

func TestFindDuplicatesSizeSampleReadsWholeSmallFile(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), "abcdefgh")
	writeTestFile(t, filepath.Join(root, "b.bin"), "abcdXfgh")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy:   DuplicateBySizeSamples,
		SampleSize: 4,
		MinSize:    1,
	})
	if len(result.Groups) != 0 {
		t.Fatalf("small files were not fully compared: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesFullHash(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "same-edges.bin"), "0123-different--ghij")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByFullHash,
		MinSize:  1,
	})
	if !hasGroup(result.Groups, "a.bin", "b.bin") {
		t.Fatalf("full-hash group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "same-edges.bin") {
		t.Fatalf("full hash grouped different contents: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesFullBytes(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "same-edges.bin"), "0123-different--ghij")
	writeTestFile(t, filepath.Join(root, "different-size.bin"), sampleBody+"!")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByFullBytes,
		MinSize:  1,
	})
	if !hasGroup(result.Groups, "a.bin", "b.bin") {
		t.Fatalf("full-bytes group missing: %+v", groupPaths(result.Groups))
	}
	if len(result.Groups) != 1 {
		t.Fatalf("full bytes produced extra groups: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesByName(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "one", "report.txt"), "short")
	writeTestFile(t, filepath.Join(root, "two", "report.txt"), "short")
	writeTestFile(t, filepath.Join(root, "three", "report.txt"), "much longer")
	writeTestFile(t, filepath.Join(root, "four", "other.txt"), "short")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByName,
		MinSize:  1,
	})
	if !hasGroup(result.Groups, "one/report.txt", "two/report.txt") {
		t.Fatalf("name group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "three/report.txt") {
		t.Fatalf("name strategy grouped different sizes: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "four/other.txt") {
		t.Fatalf("name strategy grouped different names: %+v", groupPaths(result.Groups))
	}
	if len(result.Groups) != 1 {
		t.Fatalf("name strategy produced extra groups: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesNameCaseFollowsPlatform(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "one", "Report.TXT"), "same")
	writeTestFile(t, filepath.Join(root, "two", "report.txt"), "same")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByName,
		MinSize:  1,
	})

	grouped := hasGroup(result.Groups, "one/Report.TXT", "two/report.txt")
	wantGrouped := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	if grouped != wantGrouped {
		t.Fatalf("case grouping = %v, want %v on %s", grouped, wantGrouped, runtime.GOOS)
	}
}

func TestFindDuplicatesMinSize(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), "x")
	writeTestFile(t, filepath.Join(root, "b.txt"), "x")
	writeTestFile(t, filepath.Join(root, "big-a.txt"), strings.Repeat("y", 10))
	writeTestFile(t, filepath.Join(root, "big-b.txt"), strings.Repeat("y", 10))

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateBySizeSamples,
		MinSize:  5,
	})
	if result.Files != 4 {
		t.Fatalf("files = %d, want 4", result.Files)
	}
	if result.Candidates != 2 {
		t.Fatalf("candidates = %d, want 2", result.Candidates)
	}
	if !hasGroup(result.Groups, "big-a.txt", "big-b.txt") {
		t.Fatalf("large group missing: %+v", groupPaths(result.Groups))
	}
	if len(result.Groups) != 1 {
		t.Fatalf("small files were included: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.txt"), sampleBody)
	if err := os.Symlink("a.txt", filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByFullHash, MinSize: 1})
	if !hasGroup(result.Groups, "a.txt", "b.txt") {
		t.Fatalf("group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "link.txt") {
		t.Fatalf("symlink was considered: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesSkipsHardLinkAliases(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "a.txt")
	writeTestFile(t, original, sampleBody)
	if err := os.Link(original, filepath.Join(root, "alias.txt")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByFullHash, MinSize: 1})
	if len(result.Groups) != 0 {
		t.Fatalf("hard-link aliases were reported as duplicates: %+v", groupPaths(result.Groups))
	}
	if result.Files != 2 || result.Candidates != 1 {
		t.Fatalf("counts = files %d candidates %d, want 2 and 1", result.Files, result.Candidates)
	}
}

func TestFindDuplicatesFilters(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "keep", "a.log"), sampleBody)
	writeTestFile(t, filepath.Join(root, "keep", "b.log"), sampleBody)
	writeTestFile(t, filepath.Join(root, "skip", "c.log"), sampleBody)

	set, err := filters.FromPatterns(nil, []string{"**/skip/**"}, false)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}
	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByFullHash,
		MinSize:  1,
		Filters:  set,
	})
	if !hasGroup(result.Groups, "keep/a.log", "keep/b.log") {
		t.Fatalf("group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "skip/c.log") {
		t.Fatalf("excluded file was considered: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesProgress(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.txt"), sampleBody)

	var progress []DuplicateProgress
	result := runDuplicates(t, root, DuplicateOptions{
		Strategy: DuplicateByFullHash,
		MinSize:  1,
		Progress: func(snapshot DuplicateProgress) {
			progress = append(progress, snapshot)
		},
	})

	if len(progress) == 0 {
		t.Fatal("no progress was reported")
	}
	final := progress[len(progress)-1]
	if final.Phase != DuplicateDone {
		t.Fatalf("final phase = %q, want %q", final.Phase, DuplicateDone)
	}
	if final.Groups != len(result.Groups) || final.Candidates != result.Candidates {
		t.Fatalf("final progress = %+v, result groups %d candidates %d", final, len(result.Groups), result.Candidates)
	}
	if final.Processed != result.Candidates {
		t.Fatalf("processed = %d, want %d", final.Processed, result.Candidates)
	}
	if final.ProcessedBytes != result.Bytes {
		t.Fatalf("processed bytes = %d, want %d", final.ProcessedBytes, result.Bytes)
	}

	phases := make(map[DuplicatePhase]bool)
	for _, snapshot := range progress {
		phases[snapshot.Phase] = true
	}
	for _, phase := range []DuplicatePhase{DuplicateScanning, DuplicatePreparing, DuplicateComparing, DuplicateDone} {
		if !phases[phase] {
			t.Fatalf("phase %q was never reported: %+v", phase, phases)
		}
	}
}

func TestFindDuplicatesCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 600; i++ {
		writeTestFile(t, filepath.Join(root, "file-"+strconv.Itoa(i)+".txt"), sampleBody)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result, err := FindDuplicates(ctx, DuplicateOptions{
		Root:     root,
		Strategy: DuplicateByFullHash,
		MinSize:  1,
		Progress: func(snapshot DuplicateProgress) {
			if snapshot.Phase == DuplicateScanning && snapshot.Scanned > 0 {
				cancel()
			}
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if result.Files >= 600 {
		t.Fatalf("scan ignored cancellation: files = %d", result.Files)
	}
}

func TestFindDuplicatesInvalidOptions(t *testing.T) {
	if _, err := FindDuplicates(context.Background(), DuplicateOptions{Root: "."}); err == nil {
		t.Fatal("missing strategy was accepted")
	}
	if _, err := FindDuplicates(context.Background(), DuplicateOptions{Root: ".", Strategy: DuplicateByFullHash, MinSize: -1}); err == nil {
		t.Fatal("negative minimum size was accepted")
	}
	if _, err := FindDuplicates(context.Background(), DuplicateOptions{Root: ".", Strategy: DuplicateByFullHash, SampleSize: -1}); err == nil {
		t.Fatal("negative sample size was accepted")
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := FindDuplicates(context.Background(), DuplicateOptions{Root: missing, Strategy: DuplicateByFullHash}); err == nil {
		t.Fatal("missing root was accepted")
	}
}

func TestParseDuplicateStrategy(t *testing.T) {
	for _, value := range []string{"size-samples", "full-hash", "full-bytes", "name"} {
		strategy, err := ParseDuplicateStrategy(value)
		if err != nil {
			t.Fatalf("ParseDuplicateStrategy(%q): %v", value, err)
		}
		if string(strategy) != value {
			t.Fatalf("ParseDuplicateStrategy(%q) = %q", value, strategy)
		}
	}
	if _, err := ParseDuplicateStrategy("magic"); err == nil {
		t.Fatal("unknown strategy was accepted")
	}
}

func TestDuplicateGroupsSortByWastedSpace(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "small-a.txt"), "12")
	writeTestFile(t, filepath.Join(root, "small-b.txt"), "12")
	writeTestFile(t, filepath.Join(root, "large-a.txt"), strings.Repeat("z", 10))
	writeTestFile(t, filepath.Join(root, "large-b.txt"), strings.Repeat("z", 10))

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByFullHash, MinSize: 1})
	if len(result.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(result.Groups))
	}
	if result.Groups[0].Size != 10 {
		t.Fatalf("first group size = %d, want 10", result.Groups[0].Size)
	}
	if result.Wasted() != 12 {
		t.Fatalf("wasted = %d, want 12", result.Wasted())
	}
}

func TestFindDuplicatesUnreadableFileIsReported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission model differs on Windows")
	}
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), sampleBody)
	blocked := filepath.Join(root, "blocked.txt")
	writeTestFile(t, blocked, sampleBody)
	if err := os.Chmod(blocked, 0o000); err != nil {
		t.Skipf("chmod unavailable: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o644) })

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByFullHash, MinSize: 1})
	if len(result.Errors) == 0 {
		t.Fatal("unreadable file produced no error")
	}
	if len(result.Groups) != 0 {
		t.Fatalf("unreadable file was grouped: %+v", groupPaths(result.Groups))
	}
}

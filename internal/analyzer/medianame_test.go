package analyzer

import (
	"path/filepath"
	"testing"
)

func TestMediaClassOf(t *testing.T) {
	tests := map[string]MediaClass{
		"movie.mkv":   MediaVideo,
		"clip.MP4":    MediaVideo,
		"song.flac":   MediaAudio,
		"track.MP3":   MediaAudio,
		"notes.txt":   MediaNone,
		"archive.tar": MediaNone,
		"noext":       MediaNone,
	}
	for name, want := range tests {
		if got := MediaClassOf(name); got != want {
			t.Fatalf("MediaClassOf(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestNormalizeMediaTitle(t *testing.T) {
	tests := map[string]string{
		"The.Movie.Name.2020.1080p.BluRay.x264-YIFY.mkv":        "the movie name 2020",
		"Some Show S01E02 720p WEB-DL.mkv":                      "some show s01e02",
		"Album (2019) [FLAC 24bit] - Remastered.flac":           "album 2019",
		"Movie_Name-2018-Proper-EXTENDED.mp4":                   "movie name 2018",
		"Show.S02E10.2160p.HDR10.DDP5.HEVC.mkv":                 "show s02e10",
		"Show.S02E10.2160p.HDR10.DDP5.HEVC-YIFY.mkv":            "show s02e10",
		"320kbps Song - Remaster.mp3":                           "song",
		"Some.Movie.2001.Directors.Cut.1080p.BluRay.DTS-HD.mkv": "some movie 2001",
	}
	normalizer := NewMediaNormalizer(nil)
	for input, want := range tests {
		if got := normalizer.Normalize(input); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeMediaTitleUserTokens(t *testing.T) {
	normalizer := NewMediaNormalizer([]string{"Release_Group"})
	if got := normalizer.Normalize("Movie 2020 release.group.mkv"); got != "movie 2020" {
		t.Fatalf("Normalize = %q", got)
	}
}

func TestMediaTitleSimilarity(t *testing.T) {
	if score := MediaTitleSimilarity("blade runner 2049 2017", "blade runer 2049 2017"); score < 0.85 {
		t.Fatalf("typo similarity = %f", score)
	}
	if score := MediaTitleSimilarity("alien 1979", "aliens 1986"); score >= 0.85 {
		t.Fatalf("false-positive similarity = %f", score)
	}
	if score := MediaTitleSimilarity("", ""); score != 0 {
		t.Fatalf("empty similarity = %f", score)
	}
	if score := MediaTitleSimilarity("same", "same"); score != 1 {
		t.Fatalf("exact similarity = %f", score)
	}
}

func TestFindDuplicatesMediaNameCrossExtension(t *testing.T) {
	root := t.TempDir()
	mkv := filepath.Join(root, "The.Movie.2020.1080p.BluRay.x264-YIFY.mkv")
	mp4 := filepath.Join(root, "The Movie 2020 720p WEB-DL.mp4")
	avi := filepath.Join(root, "the.movie.2020.avi")
	other := filepath.Join(root, "The.Movie.2021.mkv")
	text := filepath.Join(root, "The.Movie.2020.txt")
	for _, path := range []string{mkv, mp4, avi, other, text} {
		writeTestFile(t, path, "content")
	}

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaName})
	if !hasGroup(result.Groups, baseNames(mkv, mp4, avi)...) {
		t.Fatalf("groups = %v", groupPaths(result.Groups))
	}
	if len(result.Groups) != 1 {
		t.Fatalf("groups = %v", groupPaths(result.Groups))
	}
	if len(result.FuzzyGroups) != 0 {
		t.Fatalf("fuzzy groups = %v", groupPaths(result.FuzzyGroups))
	}
}

func TestFindDuplicatesMediaNameSameExtensionOnly(t *testing.T) {
	root := t.TempDir()
	mkvA := filepath.Join(root, "The.Movie.2020.1080p.mkv")
	mkvB := filepath.Join(root, "The.Movie.2020.720p.mkv")
	mp4 := filepath.Join(root, "The.Movie.2020.mp4")
	for _, path := range []string{mkvA, mkvB, mp4} {
		writeTestFile(t, path, "content")
	}

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy:                  DuplicateByMediaName,
		MediaRequireSameExtension: true,
	})
	if !hasGroup(result.Groups, baseNames(mkvA, mkvB)...) {
		t.Fatalf("same-extension group missing: %v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, baseNames(mkvA, mp4)...) {
		t.Fatalf("cross-extension group present: %v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesMediaNameSeparatesClasses(t *testing.T) {
	root := t.TempDir()
	video := filepath.Join(root, "Track.01.mp4")
	audio := filepath.Join(root, "Track.01.flac")
	writeTestFile(t, video, "v")
	writeTestFile(t, audio, "a")

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaName})
	if len(result.Groups) != 0 {
		t.Fatalf("video and audio grouped together: %v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesMediaNameIgnoresNonMedia(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "report.txt"), "one")
	writeTestFile(t, filepath.Join(root, "report.md"), "two")

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaName})
	if len(result.Groups) != 0 || len(result.FuzzyGroups) != 0 {
		t.Fatalf("non-media files grouped: %v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesMediaNameFuzzy(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "Blade.Runner.2049.2017.1080p.BluRay.mkv")
	typo := filepath.Join(root, "Blade.Runer.2049.2017.720p.WEB-DL.mkv")
	exactA := filepath.Join(root, "Arrival.2016.1080p.mkv")
	exactB := filepath.Join(root, "Arrival.2016.720p.mp4")
	different := filepath.Join(root, "Aliens.1986.mkv")
	for _, path := range []string{original, typo, exactA, exactB, different} {
		writeTestFile(t, path, "content")
	}

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaNameFuzzy})
	if !hasGroup(result.Groups, baseNames(exactA, exactB)...) {
		t.Fatalf("exact groups = %v", groupPaths(result.Groups))
	}
	if !hasGroup(result.FuzzyGroups, baseNames(original, typo)...) {
		t.Fatalf("fuzzy groups = %v", groupPaths(result.FuzzyGroups))
	}
	for _, group := range result.FuzzyGroups {
		if group.Similarity <= 0 || group.Similarity >= 1 {
			t.Fatalf("fuzzy similarity = %f", group.Similarity)
		}
	}
}

func TestFindDuplicatesMediaNameFuzzyThreshold(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "Blade.Runner.2049.2017.1080p.mkv")
	right := filepath.Join(root, "Blade.Runer.2049.2017.720p.mkv")
	writeTestFile(t, left, "l")
	writeTestFile(t, right, "r")

	result := runDuplicates(t, root, DuplicateOptions{
		Strategy:       DuplicateByMediaNameFuzzy,
		FuzzyThreshold: 0.99,
	})
	if len(result.FuzzyGroups) != 0 {
		t.Fatalf("fuzzy groups above threshold: %v", groupPaths(result.FuzzyGroups))
	}

	result = runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaNameFuzzy, FuzzyThreshold: 0.5})
	if !hasGroup(result.FuzzyGroups, baseNames(left, right)...) {
		t.Fatalf("fuzzy groups below threshold: %v", groupPaths(result.FuzzyGroups))
	}
}

func TestFindDuplicatesMediaNameWithoutFuzzy(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "Blade.Runner.2049.2017.1080p.mkv")
	right := filepath.Join(root, "Blade.Runer.2049.2017.720p.mkv")
	writeTestFile(t, left, "l")
	writeTestFile(t, right, "r")

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaName})
	if len(result.FuzzyGroups) != 0 {
		t.Fatalf("exact strategy produced fuzzy groups: %v", groupPaths(result.FuzzyGroups))
	}
}

func TestFindDuplicatesMediaNameWastedKeepsLargest(t *testing.T) {
	root := t.TempDir()
	large := filepath.Join(root, "Movie.2020.1080p.mkv")
	small := filepath.Join(root, "Movie.2020.480p.mp4")
	writeTestFile(t, large, "0123456789")
	writeTestFile(t, small, "0123")

	result := runDuplicates(t, root, DuplicateOptions{Strategy: DuplicateByMediaName})
	if len(result.Groups) != 1 {
		t.Fatalf("groups = %v", groupPaths(result.Groups))
	}
	group := result.Groups[0]
	if group.Size != 10 {
		t.Fatalf("group size = %d, want 10", group.Size)
	}
	if group.Wasted != 4 {
		t.Fatalf("wasted = %d, want 4", group.Wasted)
	}
}

func TestFindDuplicatesMediaNameInvalidThreshold(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "Movie.2020.mkv"), "x")
	if _, err := FindDuplicates(t.Context(), DuplicateOptions{
		Root:           root,
		Strategy:       DuplicateByMediaNameFuzzy,
		FuzzyThreshold: 1.5,
	}); err == nil {
		t.Fatal("threshold above one was accepted")
	}
}

func baseNames(paths ...string) []string {
	names := make([]string, len(paths))
	for index, path := range paths {
		names[index] = filepath.Base(path)
	}
	return names
}

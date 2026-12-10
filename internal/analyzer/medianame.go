package analyzer

import (
	"path/filepath"
	"strings"
)

// MediaClass classifies a media file as video, audio, or neither.
type MediaClass uint8

const (
	// MediaNone is a file that is not a known media container.
	MediaNone MediaClass = iota
	// MediaVideo is a video container such as mkv or mp4.
	MediaVideo
	// MediaAudio is an audio container such as flac or mp3.
	MediaAudio
)

// String returns a readable media class name.
func (c MediaClass) String() string {
	switch c {
	case MediaVideo:
		return "video"
	case MediaAudio:
		return "audio"
	default:
		return "none"
	}
}

// DefaultFuzzyThreshold is the minimum similarity for a fuzzy media-title
// match when no threshold is configured.
const DefaultFuzzyThreshold = 0.85

var mediaVideoExtensions = map[string]struct{}{
	"mkv": {}, "mp4": {}, "m4v": {}, "avi": {}, "webm": {}, "mov": {},
	"mpg": {}, "mpeg": {}, "wmv": {}, "flv": {}, "ts": {}, "m2ts": {},
	"ogv": {}, "3gp": {}, "vob": {}, "divx": {},
}

var mediaAudioExtensions = map[string]struct{}{
	"mp3": {}, "flac": {}, "wav": {}, "aac": {}, "ogg": {}, "opus": {},
	"m4a": {}, "wma": {}, "aiff": {}, "aif": {}, "alac": {}, "ape": {},
	"dsf": {}, "dff": {}, "wv": {},
}

// MediaClassOf reports whether name has a known video or audio extension.
func MediaClassOf(name string) MediaClass {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if _, ok := mediaVideoExtensions[extension]; ok {
		return MediaVideo
	}
	if _, ok := mediaAudioExtensions[extension]; ok {
		return MediaAudio
	}
	return MediaNone
}

// mediaTagTokens are release tags removed from media titles. The dictionary
// covers resolutions, sources, codecs, HDR, audio, language, edition, and
// common release-group markers.
var mediaTagTokens = map[string]struct{}{
	// Resolution.
	"480p": {}, "576p": {}, "720p": {}, "1080p": {}, "1080i": {},
	"2160p": {}, "4320p": {}, "2k": {}, "4k": {}, "8k": {}, "fhd": {},
	"hd": {}, "sd": {}, "qhd": {}, "uhd": {},
	// Source.
	"bluray": {}, "bdrip": {}, "brrip": {}, "brip": {}, "web": {},
	"webrip": {}, "webdl": {}, "hdtv": {}, "hdrip": {}, "dvdrip": {},
	"dvd": {}, "dvdr": {}, "cam": {}, "ts": {}, "tc": {}, "scr": {},
	"screener": {}, "remux": {}, "dl": {},
	// Codec.
	"x264": {}, "x265": {}, "h264": {}, "h265": {}, "hevc": {}, "avc": {},
	"av1": {}, "xvid": {}, "divx": {}, "vp9": {}, "vc1": {}, "mpeg2": {},
	"264": {}, "265": {},
	// HDR and color.
	"hdr": {}, "hdr10": {}, "hdr10plus": {}, "dv": {}, "dolby": {},
	"vision": {}, "sdr": {}, "hlg": {},
	// Audio.
	"aac": {}, "ac3": {}, "eac3": {}, "dts": {}, "dtshd": {}, "truehd": {},
	"atmos": {}, "flac": {}, "mp3": {}, "opus": {}, "lpcm": {}, "pcm": {},
	"dd": {}, "ddp": {}, "ddp5": {}, "dd5": {},
	// Language and subtitles.
	"english": {}, "eng": {}, "french": {}, "fre": {}, "fra": {},
	"german": {}, "ger": {}, "deu": {}, "spanish": {}, "spa": {},
	"italian": {}, "ita": {}, "japanese": {}, "jpn": {}, "korean": {},
	"kor": {}, "chinese": {}, "chi": {}, "zho": {}, "russian": {},
	"rus": {}, "multi": {}, "dual": {}, "dubbed": {}, "subbed": {},
	"sub": {}, "subs": {},
	// Edition and release markers.
	"proper": {}, "repack": {}, "extended": {}, "unrated": {},
	"remaster": {}, "remastered": {}, "anniversary": {}, "edition": {},
	"director": {}, "directors": {}, "cut": {}, "imax": {}, "limited": {},
	"internal": {}, "complete": {},
	// Common release groups.
	"yify": {}, "yts": {}, "rarbg": {}, "evo": {}, "fgt": {}, "eztv": {},
	"ettv": {}, "galaxy": {}, "cmrg": {}, "tigole": {}, "qxr": {},
	"psarips": {}, "nt": {},
}

// MediaNormalizer removes release tags from media file names. User tokens
// extend the built-in dictionary.
type MediaNormalizer struct {
	tokens map[string]struct{}
}

// NewMediaNormalizer builds a normalizer with the built-in dictionary plus
// extra tokens. Extra tokens are matched case-insensitively.
func NewMediaNormalizer(extra []string) *MediaNormalizer {
	tokens := make(map[string]struct{}, len(mediaTagTokens)+len(extra))
	for token := range mediaTagTokens {
		tokens[token] = struct{}{}
	}
	for _, token := range extra {
		for _, piece := range strings.FieldsFunc(strings.ToLower(token), func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < '0' || r > '9')
		}) {
			tokens[piece] = struct{}{}
		}
	}
	return &MediaNormalizer{tokens: tokens}
}

// Normalize returns the lower-cased title with separators, punctuation, and
// known release tags removed. Years, seasons, and episode markers remain.
func (n *MediaNormalizer) Normalize(name string) string {
	base := name
	if extension := filepath.Ext(base); extension != "" {
		base = strings.TrimSuffix(base, extension)
	}

	fields := strings.FieldsFunc(strings.ToLower(base), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	kept := make([]string, 0, len(fields))
	for _, field := range fields {
		if n != nil {
			if _, skip := n.tokens[field]; skip {
				continue
			}
		}
		if isMediaRateToken(field) {
			continue
		}
		kept = append(kept, field)
	}
	return strings.Join(kept, " ")
}

// isMediaRateToken reports whether a token is a bitrate or bit-depth marker
// such as 320kbps, 128kbit, or 24bit.
func isMediaRateToken(token string) bool {
	for _, suffix := range []string{"kbps", "kbit", "bit"} {
		if !strings.HasSuffix(token, suffix) {
			continue
		}
		digits := strings.TrimSuffix(token, suffix)
		if digits == "" {
			return false
		}
		for _, r := range digits {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// NormalizeMediaTitle normalizes name with the built-in token dictionary.
func NormalizeMediaTitle(name string) string {
	return NewMediaNormalizer(nil).Normalize(name)
}

// MediaTitleSimilarity compares two normalized titles. It returns a score
// between 0 and 1 based on shared character bigrams (Dice coefficient).
func MediaTitleSimilarity(left, right string) float64 {
	if left == right {
		if left == "" {
			return 0
		}
		return 1
	}
	leftBigrams := titleBigrams(left)
	rightBigrams := titleBigrams(right)
	if len(leftBigrams) == 0 || len(rightBigrams) == 0 {
		return 0
	}

	counts := make(map[string]int, len(leftBigrams))
	for _, bigram := range leftBigrams {
		counts[bigram]++
	}
	shared := 0
	for _, bigram := range rightBigrams {
		if counts[bigram] > 0 {
			counts[bigram]--
			shared++
		}
	}
	return 2 * float64(shared) / float64(len(leftBigrams)+len(rightBigrams))
}

func titleBigrams(title string) []string {
	runes := []rune(title)
	if len(runes) == 0 {
		return nil
	}
	if len(runes) == 1 {
		return []string{string(runes)}
	}
	bigrams := make([]string, 0, len(runes)-1)
	for index := 0; index < len(runes)-1; index++ {
		bigrams = append(bigrams, string(runes[index:index+2]))
	}
	return bigrams
}

// normalizedMediaTitle is the value used to group candidates.
type normalizedMediaTitle struct {
	title string
	class MediaClass
}

func normalizeMediaName(normalizer *MediaNormalizer, name string) normalizedMediaTitle {
	return normalizedMediaTitle{
		title: normalizer.Normalize(name),
		class: MediaClassOf(name),
	}
}

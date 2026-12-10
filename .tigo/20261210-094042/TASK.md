# Add normalized media-title duplicate matching

- STATUS: CLOSED
- PRIORITY: 78
- TAGS: v1, analysis, duplicates, media

Find duplicate video and audio files by normalized titles plus optional fuzzy similarity, covering the same title at different qualities, encodings, and containers.

Normalization:
- Lowercase, strip the extension, normalize separators and punctuation, and collapse whitespace.
- Remove video tags: resolution (720p, 1080p, 4K), source (BluRay, WEB-DL, HDTV), codec (x264, x265, HEVC, AV1), HDR, audio, language, and release-group tokens.
- Remove audio tags: bitrate, format, edition, remaster, and release-group tokens.
- Preserve year, season, episode, and title words.
- Built-in token dictionary with user extensions from config.

Matching:
- Media-name normalized-exact strategy groups equal normalized titles across media container extensions (mkv, mp4, avi, webm, and similar; audio formats likewise).
- Optional fuzzy strategy compares normalized titles with a configurable threshold and a minimum score, and requires the same media class (video with video, audio with audio).
- Fuzzy matches appear in a separate section with a similarity score and are never preselected for deletion. Normalized exact matches can be preselected.
- Groups show wasted-space totals and the selected files.

Acceptance criteria:
- Add the media-name and fuzzy options to the duplicate config schema and settings task scope.
- Unit tests cover normalization examples, cross-extension grouping, fuzzy thresholds, and false-positive guards.
- Tasks 20261210-074155 and 20261210-074227 reference this work.
- README and docs describe when to use name-based matching.

Related: Task(20261210-074155), Task(20261210-074227).

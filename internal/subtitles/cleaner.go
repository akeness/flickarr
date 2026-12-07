package subtitles

import (
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

type CleanOptions struct {
	RemoveAds            bool     `json:"removeAds"`
	StripHI              bool     `json:"stripHi"`
	NormalizeUTF8        bool     `json:"normalizeUtf8"`
	CustomBlockedPhrases []string `json:"customBlockedPhrases,omitempty"`
}

type CleanResult struct {
	Cleaned        string   `json:"cleaned"`
	OriginalCues   int      `json:"originalCues"`
	KeptCues       int      `json:"keptCues"`
	RemovedCues    int      `json:"removedCues"`
	RemovedSamples []string `json:"removedSamples"`
}

type cue struct {
	Timing string
	Lines  []string
}

var (
	reAdPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bopensubtitles(\.org|\.com)?\b`),
		regexp.MustCompile(`(?i)\bdownloaded\s+from\b`),
		regexp.MustCompile(`(?i)\badvertise\s+your\s+(product|brand)\b`),
		regexp.MustCompile(`(?i)\bsupport\s+us\s+and\s+become\s+vip\b`),
		regexp.MustCompile(`(?i)\b(subtitles?|synced|resynced|corrected|ripped|transcribed|encoded)\s+(and\s+\w+\s+)?by\b`),
		regexp.MustCompile(`(?i)\b(yts|yify|rarbg|psa|pahe|subscene|subdl|addic7ed|podnapisi|tvsubtitles|explosiveskull|mkvcage)\b`),
		regexp.MustCompile(`(?i)\b(https?://|www\.)\S+`),
		regexp.MustCompile(`(?i)\b[a-z0-9-]+\.(org|net|com|tv|cc|io|to|me)/?\b`),
		regexp.MustCompile(`(?i)\b(t\.me/|discord\.gg/|telegram\s*:|follow\s+us\s+on)\b`),
		regexp.MustCompile(`(?i)\bplease\s+rate\s+this\s+subtitle\b`),
		regexp.MustCompile(`(?i)\b(watch|stream)\s+(free\s+)?movies\s+(online|at)\b`),
		regexp.MustCompile(`(?i)\bcaptioning\s+(provided|funded|sponsored)\s+by\b`),
	}
	reHIBlock   = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)`)
	reMusicLine = regexp.MustCompile(`^[♪♫#\s-]+$`)
	reMusicChar = regexp.MustCompile(`[♪♫]+`)
	reSpeaker   = regexp.MustCompile(`^\s*[A-Z][A-Z0-9 .'-]{1,22}:\s+`)
)

// Clean parses an SRT (or VTT-like) subtitle string, strips promotional ads/credits and optional
// hearing-impaired (SDH) tags, normalizes UTF-8/line endings, and cleanly renumbers cues 1..N.
func Clean(raw string, opts CleanOptions) CleanResult {
	text := raw
	if opts.NormalizeUTF8 {
		text = normalizeText(text)
	} else {
		text = strings.TrimPrefix(text, "\uFEFF")
		text = strings.ReplaceAll(text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
	}

	cues := parseSRT(text)
	kept := make([]cue, 0, len(cues))
	removedSamples := []string{}

	customLower := make([]string, 0, len(opts.CustomBlockedPhrases))
	for _, p := range opts.CustomBlockedPhrases {
		if t := strings.ToLower(strings.TrimSpace(p)); t != "" {
			customLower = append(customLower, t)
		}
	}

	for _, c := range cues {
		joined := strings.Join(c.Lines, " ")
		if opts.RemoveAds && isAdOrCredit(joined, customLower) {
			if len(removedSamples) < 12 {
				removedSamples = append(removedSamples, truncate(joined, 120))
			}
			continue
		}

		lines := make([]string, 0, len(c.Lines))
		for _, ln := range c.Lines {
			cur := ln
			if opts.StripHI {
				cur = stripHILine(cur)
			}
			cur = strings.TrimSpace(cur)
			if cur != "" {
				lines = append(lines, cur)
			}
		}
		if len(lines) == 0 {
			if len(removedSamples) < 12 {
				removedSamples = append(removedSamples, "[HI] "+truncate(joined, 110))
			}
			continue
		}
		kept = append(kept, cue{Timing: c.Timing, Lines: lines})
	}

	var b strings.Builder
	for i, c := range kept {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%d\n%s\n%s\n", i+1, c.Timing, strings.Join(c.Lines, "\n"))
	}

	return CleanResult{
		Cleaned:        b.String(),
		OriginalCues:   len(cues),
		KeptCues:       len(kept),
		RemovedCues:    len(cues) - len(kept),
		RemovedSamples: removedSamples,
	}
}

func isAdOrCredit(text string, customLower []string) bool {
	plain := stripHTMLTags(text)
	for _, re := range reAdPatterns {
		if re.MatchString(plain) {
			return true
		}
	}
	lower := strings.ToLower(plain)
	for _, needle := range customLower {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func stripHILine(line string) string {
	s := strings.TrimSpace(line)
	if s == "" {
		return ""
	}
	if reMusicLine.MatchString(s) || (strings.HasPrefix(s, "♪") && strings.HasSuffix(s, "♪")) || (strings.HasPrefix(s, "♫") && strings.HasSuffix(s, "♫")) {
		return ""
	}
	s = reMusicChar.ReplaceAllString(s, "")
	s = reHIBlock.ReplaceAllString(s, "")
	s = reSpeaker.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "-" || s == "—" || s == ":" {
		return ""
	}
	return s
}

func parseSRT(text string) []cue {
	blocks := regexp.MustCompile(`\n\s*\n`).Split(strings.TrimSpace(text), -1)
	out := make([]cue, 0, len(blocks))
	for _, blk := range blocks {
		rawLines := strings.Split(strings.TrimSpace(blk), "\n")
		if len(rawLines) < 2 {
			continue
		}
		timingIdx := -1
		for i, ln := range rawLines {
			if strings.Contains(ln, "-->") {
				timingIdx = i
				break
			}
		}
		if timingIdx < 0 || timingIdx+1 >= len(rawLines) {
			continue
		}
		timing := strings.TrimSpace(rawLines[timingIdx])
		content := rawLines[timingIdx+1:]
		out = append(out, cue{Timing: timing, Lines: content})
	}
	return out
}

func normalizeText(s string) string {
	// Convert invalid UTF-8 bytes (Windows-1252 / Latin-1) into clean UTF-8 runes
	if !utf8.ValidString(s) {
		var b strings.Builder
		b.Grow(len(s))
		for i := 0; i < len(s); i++ {
			b.WriteRune(rune(s[i]))
		}
		s = b.String()
	}
	s = strings.TrimPrefix(s, "\uFEFF")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

var reHTMLTag = regexp.MustCompile(`<[^>]+>`)

func stripHTMLTags(s string) string {
	return strings.TrimSpace(reHTMLTag.ReplaceAllString(s, ""))
}

func truncate(s string, max int) string {
	s = strings.Join(strings.Fields(stripHTMLTags(s)), " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// ComputeMovieHash calculates the standard 64-bit OpenSubtitles moviehash
// (file size + sum of first 64KB and last 64KB as little-endian uint64s).
func ComputeMovieHash(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	const chunk = 65536
	size := st.Size()
	if size < chunk*2 {
		return "", size, fmt.Errorf("file too small for moviehash")
	}
	hash := uint64(size)
	buf := make([]byte, chunk)
	if _, err := f.ReadAt(buf, 0); err != nil {
		return "", size, err
	}
	for i := 0; i < chunk; i += 8 {
		hash += binary.LittleEndian.Uint64(buf[i : i+8])
	}
	if _, err := f.ReadAt(buf, size-chunk); err != nil {
		return "", size, err
	}
	for i := 0; i < chunk; i += 8 {
		hash += binary.LittleEndian.Uint64(buf[i : i+8])
	}
	return fmt.Sprintf("%016x", hash), size, nil
}

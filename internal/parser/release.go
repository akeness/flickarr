package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type ParsedRelease struct {
	Raw          string   `json:"raw"`
	Title        string   `json:"title"`
	Year         int      `json:"year,omitempty"`
	MediaType    string   `json:"mediaType"` // movie | tv
	Season       int      `json:"season,omitempty"`
	Episode      int      `json:"episode,omitempty"`
	SeasonPack   bool     `json:"seasonPack,omitempty"`
	Resolution   string   `json:"resolution"` // 2160p | 1080p | 720p | 480p | unknown
	Source       string   `json:"source"`     // REMUX | BluRay | WEB-DL | WEBRip | HDTV | CAM | unknown
	Codec        string   `json:"codec"`      // AV1 | HEVC | H264 | unknown
	HDR          string   `json:"hdr,omitempty"`
	Audio        string   `json:"audio,omitempty"`
	DualAudio    bool     `json:"dualAudio,omitempty"`
	Proper       bool     `json:"proper,omitempty"`
	Repack       bool     `json:"repack,omitempty"`
	ReleaseGroup string   `json:"releaseGroup,omitempty"`
	Tags         []string `json:"tags"`
}

type ScoreReason struct {
	Rule   string `json:"rule"`
	Points int    `json:"points"`
}

type ScoreResult struct {
	Parsed   ParsedRelease `json:"parsed"`
	Profile  string        `json:"profile"`
	Score    int           `json:"score"`
	Rejected bool          `json:"rejected"`
	Reasons  []ScoreReason `json:"reasons"`
}

type ProfileWeights struct {
	Slug         string         `json:"slug"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	MinScore     int            `json:"minScore"`
	UpgradeUntil int            `json:"upgradeUntil,omitempty"`
	AutoUpgrade  bool           `json:"autoUpgrade"`
	RejectCAM    bool           `json:"rejectCam"`
	Resolution   map[string]int `json:"resolution"`
	Source       map[string]int `json:"source"`
	Codec        map[string]int `json:"codec"`
	HDRBonus     int            `json:"hdrBonus"`
	AtmosBonus   int            `json:"atmosBonus"`
	DualAudio    int            `json:"dualAudioBonus"`
	ProperBonus  int            `json:"properBonus"`
	MinSizeGB    float64        `json:"minSizeGb,omitempty"`
	MaxSizeGB    float64        `json:"maxSizeGb,omitempty"`
	MinEpisodeMB float64        `json:"minEpisodeMb,omitempty"`
	MaxEpisodeMB float64        `json:"maxEpisodeMb,omitempty"`
	MaxPackGB    float64        `json:"maxPackGb,omitempty"`
}

type ReleaseRules struct {
	Scope                  string   `json:"scope"` // global or shelf slug
	MinSeeders             int      `json:"minSeeders"`
	BlockedKeywords        []string `json:"blockedKeywords"`
	RequiredKeywords       []string `json:"requiredKeywords"`
	PreferredGroups        []string `json:"preferredGroups"`
	PreferredGroupBonus    int      `json:"preferredGroupBonus"`
	PreferredLanguages     []string `json:"preferredLanguages"`
	DelayMinutes           int      `json:"delayMinutes"`
	MaxConcurrentDownloads int      `json:"maxConcurrentDownloads"`
}

func DefaultRules() ReleaseRules {
	return ReleaseRules{
		Scope:                  "global",
		MinSeeders:             2,
		BlockedKeywords:        []string{"CAM", "HDCAM", "TS", "TELESYNC", "KORSUB", "HC", "SAMPLE"},
		RequiredKeywords:       []string{},
		PreferredGroups:        []string{"FraMeSToR", "NTb", "FLUX", "EMBER", "SubsPlease"},
		PreferredGroupBonus:    150,
		PreferredLanguages:     []string{"Original", "English"},
		DelayMinutes:           0,
		MaxConcurrentDownloads: 3,
	}
}

var (
	reSeasonEp   = regexp.MustCompile(`(?i)\bS(\d{1,2})E(\d{1,3})\b|\b(\d{1,2})x(\d{2,3})\b`)
	reSeasonPack = regexp.MustCompile(`(?i)\bS(\d{1,2})\b|\bSeason[\s._-]+(\d{1,2})\b`)
	reYear       = regexp.MustCompile(`\b(19\d{2}|20\d{2})\b`)
	reRes2160    = regexp.MustCompile(`(?i)\b(2160p|4K|UHD)\b`)
	reRes1080    = regexp.MustCompile(`(?i)\b1080[pi]\b`)
	reRes720     = regexp.MustCompile(`(?i)\b720p\b`)
	reRes480     = regexp.MustCompile(`(?i)\b(480p|576p|SD)\b`)
	reRemux      = regexp.MustCompile(`(?i)\bREMUX\b`)
	reBluRay     = regexp.MustCompile(`(?i)\b(Blu-?Ray|BDRip|BRRip)\b`)
	reWebDL      = regexp.MustCompile(`(?i)\b(WEB-?DL|AMZN|NF|DSNP|ATVP|HMAX)\b`)
	reWebRip     = regexp.MustCompile(`(?i)\bWEBRip\b`)
	reHDTV       = regexp.MustCompile(`(?i)\bHDTV\b`)
	reCAM        = regexp.MustCompile(`(?i)\b(CAM|HDCAM|TS|TELESYNC|TC|TELECINE|SCR|SCREENER|R5)\b`)
	reAV1        = regexp.MustCompile(`(?i)\bAV1\b`)
	reHEVC       = regexp.MustCompile(`(?i)\b(HEVC|[xh]\.?265)\b`)
	reH264       = regexp.MustCompile(`(?i)\b(AVC|[xh]\.?264)\b`)
	reDV         = regexp.MustCompile(`(?i)\b(DoVi|DV|Dolby[\s._-]*Vision)\b`)
	reHDR10Plus  = regexp.MustCompile(`(?i)\bHDR10\+|HDR10Plus\b`)
	reHDR10      = regexp.MustCompile(`(?i)\bHDR10?\b`)
	reAtmos      = regexp.MustCompile(`(?i)\bAtmos\b`)
	reTrueHD     = regexp.MustCompile(`(?i)\bTrueHD\b`)
	reDTSHD      = regexp.MustCompile(`(?i)\bDTS-?HD[\s._-]*MA\b`)
	reDDP        = regexp.MustCompile(`(?i)\b(DDP|DD\+|EAC3|E-AC-3)\b`)
	reDualAudio  = regexp.MustCompile(`(?i)\b(Dual[\s._-]*Audio|Multi[\s._-]*Audio)\b`)
	reProper     = regexp.MustCompile(`(?i)\bPROPER\b`)
	reRepack     = regexp.MustCompile(`(?i)\bREPACK\b`)
	reGroup      = regexp.MustCompile(`-([A-Za-z0-9]{2,18})(?:\.[a-z0-9]{2,4})?$`)
	reCleanSplit = regexp.MustCompile(`(?i)\b(2160p|1080[pi]|720p|480p|S\d{1,2}E\d{1,3}|S\d{1,2}|Blu-?Ray|WEB-?DL|WEBRip|REMUX|HDTV|CAM|HDCAM)\b`)
)

func DefaultProfiles() []ProfileWeights {
	return []ProfileWeights{
		{
			Slug:         "balanced-1080p",
			Name:         "Balanced 1080p",
			Description:  "Crisp 1080p WEB-DL & BluRay with smart HEVC/H.264 preference — ideal daily driver.",
			MinScore:     400,
			UpgradeUntil: 1450,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"1080p": 800, "2160p": 350, "720p": 250, "480p": -300},
			Source:       map[string]int{"WEB-DL": 500, "BluRay": 550, "REMUX": 300, "WEBRip": 300, "HDTV": 150, "CAM": -2000},
			Codec:        map[string]int{"HEVC": 160, "AV1": 140, "H264": 120},
			HDRBonus:     80,
			AtmosBonus:   100,
			ProperBonus:  60,
			MinSizeGB:    0.8,
			MaxSizeGB:    18,
			MinEpisodeMB: 200,
			MaxEpisodeMB: 3500,
			MaxPackGB:    45,
		},
		{
			Slug:         "direct-play-1080p",
			Name:         "Direct Play 1080p (H.264)",
			Description:  "Maximum Jellyfin/Plex Direct Play (~99% of TVs, browsers & phones) — avoids AV1/TrueHD transcoding.",
			MinScore:     400,
			UpgradeUntil: 1450,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"1080p": 850, "720p": 300, "2160p": 150, "480p": -300},
			Source:       map[string]int{"WEB-DL": 600, "BluRay": 500, "WEBRip": 350, "REMUX": -300, "HDTV": 150, "CAM": -2000},
			Codec:        map[string]int{"H264": 350, "HEVC": 120, "AV1": -200},
			HDRBonus:     0,
			AtmosBonus:   -100,
			ProperBonus:  60,
			MinSizeGB:    0.8,
			MaxSizeGB:    14,
			MinEpisodeMB: 200,
			MaxEpisodeMB: 3000,
			MaxPackGB:    40,
		},
		{
			Slug:         "compact-hevc-av1",
			Name:         "Compact HEVC / AV1",
			Description:  "Storage-friendly modern AV1 & x265 encodes for high-efficiency Jellyfin/Plex servers.",
			MinScore:     350,
			UpgradeUntil: 1400,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"1080p": 850, "720p": 400, "2160p": 200, "480p": -200},
			Source:       map[string]int{"WEB-DL": 450, "BluRay": 500, "WEBRip": 350, "REMUX": -400, "HDTV": 150, "CAM": -2000},
			Codec:        map[string]int{"AV1": 450, "HEVC": 400, "H264": 50},
			HDRBonus:     60,
			AtmosBonus:   40,
			ProperBonus:  50,
			MinSizeGB:    0.4,
			MaxSizeGB:    6,
			MinEpisodeMB: 120,
			MaxEpisodeMB: 1400,
			MaxPackGB:    18,
		},
		{
			Slug:         "4k-hdr-dv",
			Name:         "4K HDR / Dolby Vision",
			Description:  "2160p Dolby Vision / HDR10+ WEB-DL & BluRay with Atmos / TrueHD audio.",
			MinScore:     700,
			UpgradeUntil: 2300,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"2160p": 1200, "1080p": 300, "720p": -400, "480p": -800},
			Source:       map[string]int{"BluRay": 650, "WEB-DL": 600, "REMUX": 500, "WEBRip": 200, "HDTV": -200, "CAM": -2000},
			Codec:        map[string]int{"HEVC": 250, "AV1": 220, "H264": 40},
			HDRBonus:     350,
			AtmosBonus:   250,
			ProperBonus:  80,
			MinSizeGB:    4,
			MaxSizeGB:    45,
			MinEpisodeMB: 800,
			MaxEpisodeMB: 10000,
			MaxPackGB:    120,
		},
		{
			Slug:         "4k-remux",
			Name:         "4K Remux Archival",
			Description:  "Uncompressed 2160p BluRay Remux with lossless TrueHD Atmos / DTS-HD MA.",
			MinScore:     1200,
			UpgradeUntil: 3200,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"2160p": 1400, "1080p": 100, "720p": -800, "480p": -1000},
			Source:       map[string]int{"REMUX": 1200, "BluRay": 400, "WEB-DL": 150, "WEBRip": -300, "HDTV": -500, "CAM": -3000},
			Codec:        map[string]int{"HEVC": 200, "AV1": 100, "H264": 50},
			HDRBonus:     300,
			AtmosBonus:   350,
			ProperBonus:  100,
			MinSizeGB:    15,
			MaxSizeGB:    120,
			MinEpisodeMB: 2000,
			MaxEpisodeMB: 25000,
			MaxPackGB:    250,
		},
		{
			Slug:         "anime-dual-audio",
			Name:         "Anime Dual-Audio 1080p",
			Description:  "1080p BluRay / WEB-DL prioritizing Dual-Audio and clean HEVC/H.264 encodes.",
			MinScore:     450,
			UpgradeUntil: 1950,
			AutoUpgrade:  true,
			RejectCAM:    true,
			Resolution:   map[string]int{"1080p": 900, "720p": 350, "2160p": 250, "480p": -400},
			Source:       map[string]int{"BluRay": 600, "WEB-DL": 500, "WEBRip": 300, "REMUX": 200, "HDTV": 100, "CAM": -2000},
			Codec:        map[string]int{"HEVC": 260, "AV1": 220, "H264": 150},
			HDRBonus:     50,
			AtmosBonus:   40,
			DualAudio:    450,
			ProperBonus:  80,
			MinSizeGB:    0.5,
			MaxSizeGB:    12,
			MinEpisodeMB: 150,
			MaxEpisodeMB: 3000,
			MaxPackGB:    45,
		},
	}
}

func Parse(raw string) ParsedRelease {
	name := strings.TrimSpace(raw)
	p := ParsedRelease{
		Raw:        name,
		MediaType:  "movie",
		Resolution: "unknown",
		Source:     "unknown",
		Codec:      "unknown",
		Tags:       []string{},
	}

	if m := reSeasonEp.FindStringSubmatch(name); len(m) > 0 {
		p.MediaType = "tv"
		if m[1] != "" {
			p.Season, _ = strconv.Atoi(m[1])
			p.Episode, _ = strconv.Atoi(m[2])
		} else if m[3] != "" {
			p.Season, _ = strconv.Atoi(m[3])
			p.Episode, _ = strconv.Atoi(m[4])
		}
		p.Tags = append(p.Tags, fmt.Sprintf("S%02dE%02d", p.Season, p.Episode))
	} else if m := reSeasonPack.FindStringSubmatch(name); len(m) > 0 {
		p.MediaType = "tv"
		p.SeasonPack = true
		sStr := m[1]
		if sStr == "" {
			sStr = m[2]
		}
		p.Season, _ = strconv.Atoi(sStr)
		p.Tags = append(p.Tags, fmt.Sprintf("S%02d Pack", p.Season))
	}

	if matches := reYear.FindAllString(name, -1); len(matches) > 0 {
		for _, yStr := range matches {
			y, _ := strconv.Atoi(yStr)
			if y >= 1920 && y <= 2035 {
				p.Year = y
				break
			}
		}
	}

	switch {
	case reRes2160.MatchString(name):
		p.Resolution = "2160p"
	case reRes1080.MatchString(name):
		p.Resolution = "1080p"
	case reRes720.MatchString(name):
		p.Resolution = "720p"
	case reRes480.MatchString(name):
		p.Resolution = "480p"
	}
	if p.Resolution != "unknown" {
		p.Tags = append(p.Tags, p.Resolution)
	}

	switch {
	case reCAM.MatchString(name):
		p.Source = "CAM"
	case reRemux.MatchString(name):
		p.Source = "REMUX"
	case reBluRay.MatchString(name):
		p.Source = "BluRay"
	case reWebDL.MatchString(name):
		p.Source = "WEB-DL"
	case reWebRip.MatchString(name):
		p.Source = "WEBRip"
	case reHDTV.MatchString(name):
		p.Source = "HDTV"
	}
	if p.Source != "unknown" {
		p.Tags = append(p.Tags, p.Source)
	}

	switch {
	case reAV1.MatchString(name):
		p.Codec = "AV1"
	case reHEVC.MatchString(name):
		p.Codec = "HEVC"
	case reH264.MatchString(name):
		p.Codec = "H264"
	}
	if p.Codec != "unknown" {
		p.Tags = append(p.Tags, p.Codec)
	}

	switch {
	case reDV.MatchString(name) && reHDR10.MatchString(name):
		p.HDR = "DV+HDR10"
	case reDV.MatchString(name):
		p.HDR = "DV"
	case reHDR10Plus.MatchString(name):
		p.HDR = "HDR10+"
	case reHDR10.MatchString(name):
		p.HDR = "HDR10"
	}
	if p.HDR != "" {
		p.Tags = append(p.Tags, p.HDR)
	}

	switch {
	case reTrueHD.MatchString(name) && reAtmos.MatchString(name):
		p.Audio = "TrueHD Atmos"
	case reAtmos.MatchString(name):
		p.Audio = "Atmos"
	case reTrueHD.MatchString(name):
		p.Audio = "TrueHD"
	case reDTSHD.MatchString(name):
		p.Audio = "DTS-HD MA"
	case reDDP.MatchString(name):
		p.Audio = "DDP"
	}
	if p.Audio != "" {
		p.Tags = append(p.Tags, p.Audio)
	}

	if reDualAudio.MatchString(name) {
		p.DualAudio = true
		p.Tags = append(p.Tags, "Dual-Audio")
	}
	if reProper.MatchString(name) {
		p.Proper = true
		p.Tags = append(p.Tags, "PROPER")
	}
	if reRepack.MatchString(name) {
		p.Repack = true
		p.Tags = append(p.Tags, "REPACK")
	}
	if m := reGroup.FindStringSubmatch(name); len(m) > 1 {
		p.ReleaseGroup = m[1]
	}

	clean := name
	if loc := reCleanSplit.FindStringIndex(clean); loc != nil && loc[0] > 1 {
		clean = clean[:loc[0]]
	}
	if p.Year > 0 {
		if idx := strings.Index(clean, strconv.Itoa(p.Year)); idx > 1 {
			clean = clean[:idx]
		}
	}
	clean = strings.NewReplacer(".", " ", "_", " ").Replace(clean)
	clean = strings.Trim(clean, " -()[]")
	p.Title = strings.Join(strings.Fields(clean), " ")
	return p
}

func Score(raw string, sizeBytes int64, profile ProfileWeights) ScoreResult {
	return ScoreWithRules(raw, sizeBytes, -1, profile, ReleaseRules{})
}

func ScoreWithRules(raw string, sizeBytes int64, seeders int, profile ProfileWeights, rules ReleaseRules) ScoreResult {
	p := Parse(raw)
	res := ScoreResult{
		Parsed:  p,
		Profile: profile.Name,
		Reasons: []ScoreReason{},
	}
	add := func(rule string, pts int) {
		if pts == 0 {
			return
		}
		res.Score += pts
		res.Reasons = append(res.Reasons, ScoreReason{Rule: rule, Points: pts})
	}

	if profile.RejectCAM && p.Source == "CAM" {
		res.Rejected = true
		add("CAM/TS rejected by profile", -2000)
	}
	if pts, ok := profile.Resolution[p.Resolution]; ok {
		add("Resolution "+p.Resolution, pts)
	}
	if pts, ok := profile.Source[p.Source]; ok {
		add("Source "+p.Source, pts)
	}
	if pts, ok := profile.Codec[p.Codec]; ok {
		add("Codec "+p.Codec, pts)
	}
	if p.HDR != "" && profile.HDRBonus != 0 {
		add("HDR "+p.HDR, profile.HDRBonus)
	}
	if (strings.Contains(p.Audio, "Atmos") || strings.Contains(p.Audio, "TrueHD") || strings.Contains(p.Audio, "DTS-HD")) && profile.AtmosBonus != 0 {
		add("Audio "+p.Audio, profile.AtmosBonus)
	}
	if p.DualAudio && profile.DualAudio != 0 {
		add("Dual-Audio", profile.DualAudio)
	}
	if (p.Proper || p.Repack) && profile.ProperBonus != 0 {
		add("PROPER/REPACK", profile.ProperBonus)
	}

	// File size guardrails (movie GB vs episode MB vs season pack GB)
	if sizeBytes > 0 {
		gb := float64(sizeBytes) / (1024 * 1024 * 1024)
		mb := float64(sizeBytes) / (1024 * 1024)
		if p.MediaType == "tv" && p.SeasonPack {
			if profile.MaxPackGB > 0 && gb > profile.MaxPackGB {
				res.Rejected = true
				add(fmt.Sprintf("Pack %.1fGB exceeds %.0fGB cap", gb, profile.MaxPackGB), -1000)
			}
		} else if p.MediaType == "tv" {
			if profile.MaxEpisodeMB > 0 && mb > profile.MaxEpisodeMB {
				res.Rejected = true
				add(fmt.Sprintf("Episode %.0fMB exceeds %.0fMB cap", mb, profile.MaxEpisodeMB), -1000)
			}
			if profile.MinEpisodeMB > 0 && mb < profile.MinEpisodeMB {
				res.Rejected = true
				add(fmt.Sprintf("Episode %.0fMB below %.0fMB min", mb, profile.MinEpisodeMB), -800)
			}
		} else {
			if profile.MaxSizeGB > 0 && gb > profile.MaxSizeGB {
				res.Rejected = true
				add(fmt.Sprintf("Size %.1fGB exceeds %.1fGB max", gb, profile.MaxSizeGB), -1000)
			}
			if profile.MinSizeGB > 0 && gb < profile.MinSizeGB {
				res.Rejected = true
				add(fmt.Sprintf("Size %.2fGB below %.1fGB min", gb, profile.MinSizeGB), -800)
			}
		}
	}

	// Release rules: min seeders, blocked/required keywords, preferred release groups
	if seeders >= 0 && rules.MinSeeders > 0 && seeders < rules.MinSeeders {
		res.Rejected = true
		add(fmt.Sprintf("Seeders %d below min %d", seeders, rules.MinSeeders), -900)
	}
	upperRaw := strings.ToUpper(raw)
	for _, kw := range rules.BlockedKeywords {
		k := strings.TrimSpace(kw)
		if k == "" {
			continue
		}
		if hasToken(upperRaw, strings.ToUpper(k)) {
			res.Rejected = true
			add("Blocked keyword: "+k, -1500)
		}
	}
	if len(rules.RequiredKeywords) > 0 {
		matchedAny := false
		active := 0
		for _, kw := range rules.RequiredKeywords {
			k := strings.TrimSpace(kw)
			if k == "" {
				continue
			}
			active++
			if hasToken(upperRaw, strings.ToUpper(k)) {
				matchedAny = true
				break
			}
		}
		if active > 0 && !matchedAny {
			res.Rejected = true
			add("Missing required keyword", -1200)
		}
	}
	if p.ReleaseGroup != "" && len(rules.PreferredGroups) > 0 {
		bonus := rules.PreferredGroupBonus
		if bonus == 0 {
			bonus = 150
		}
		for _, g := range rules.PreferredGroups {
			if strings.EqualFold(strings.TrimSpace(g), p.ReleaseGroup) {
				add("Preferred group: "+p.ReleaseGroup, bonus)
				break
			}
		}
	}

	if res.Score < profile.MinScore {
		res.Rejected = true
	}
	return res
}

func hasToken(upperRaw, upperNeedle string) bool {
	re, err := regexp.Compile(`(?i)(^|[^A-Z0-9])` + regexp.QuoteMeta(upperNeedle) + `([^A-Z0-9]|$)`)
	if err != nil {
		return strings.Contains(upperRaw, upperNeedle)
	}
	return re.MatchString(upperRaw)
}

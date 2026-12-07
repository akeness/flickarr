package parser

import "testing"

func TestParseMovie4KRemux(t *testing.T) {
	p := Parse("Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.TrueHD.Atmos.HEVC-FraMeSToR.mkv")
	if p.MediaType != "movie" || p.Year != 2024 || p.Title != "Dune Part Two" {
		t.Fatalf("unexpected title/type/year: %+v", p)
	}
	if p.Resolution != "2160p" || p.Source != "REMUX" || p.Codec != "HEVC" || p.HDR != "DV+HDR10" || p.Audio != "TrueHD Atmos" || p.ReleaseGroup != "FraMeSToR" {
		t.Fatalf("unexpected media traits: %+v", p)
	}
}

func TestParseTVEpisodeAndSeasonPack(t *testing.T) {
	ep := Parse("Severance.S02E04.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb.mkv")
	if ep.MediaType != "tv" || ep.Season != 2 || ep.Episode != 4 || ep.SeasonPack {
		t.Fatalf("unexpected episode parse: %+v", ep)
	}
	if ep.Resolution != "1080p" || ep.Source != "WEB-DL" || ep.Codec != "H264" || ep.ReleaseGroup != "NTb" {
		t.Fatalf("unexpected episode traits: %+v", ep)
	}

	pack := Parse("Breaking.Bad.S05.1080p.BluRay.x265.AV1-GROUP")
	if pack.MediaType != "tv" || !pack.SeasonPack || pack.Season != 5 {
		t.Fatalf("unexpected season pack parse: %+v", pack)
	}
}

func TestExplainableQualityScoring(t *testing.T) {
	profiles := DefaultProfiles()
	balanced := profiles[0]
	compact := profiles[1]
	remux := profiles[3]

	cam := Score("Some.Movie.2026.1080p.HDCAM.x264-BAD", 2*1024*1024*1024, balanced)
	if !cam.Rejected {
		t.Fatalf("expected CAM to be rejected: %+v", cam)
	}

	webdl := Score("Some.Movie.2026.1080p.WEB-DL.HEVC.HDR10-FLUX", 4*1024*1024*1024, balanced)
	if webdl.Rejected || webdl.Score < 1400 || len(webdl.Reasons) < 3 {
		t.Fatalf("expected strong explainable score: %+v", webdl)
	}

	av1 := Score("Some.Movie.2026.1080p.BluRay.AV1-COMPACT", 3*1024*1024*1024, compact)
	h264 := Score("Some.Movie.2026.1080p.BluRay.x264-BIG", 3*1024*1024*1024, compact)
	if av1.Score <= h264.Score {
		t.Fatalf("expected AV1 (%d) to beat H264 (%d) on Compact profile", av1.Score, h264.Score)
	}

	uhd := Score("Oppenheimer.2023.2160p.BluRay.REMUX.HDR10.TrueHD.Atmos.HEVC-EPSiLON", 70*1024*1024*1024, remux)
	if uhd.Rejected || uhd.Score < 3000 {
		t.Fatalf("expected 4K Remux to score high on Remux profile: %+v", uhd)
	}
}

package parser

import "testing"

func TestParseAndScore(t *testing.T) {
	profiles := DefaultProfiles()
	bySlug := map[string]ProfileWeights{}
	for _, p := range profiles {
		bySlug[p.Slug] = p
	}

	r1 := Score("Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.TrueHD.Atmos.HEVC-FraMeSToR.mkv", 62*1024*1024*1024, bySlug["4k-remux"])
	if r1.Rejected || r1.Score < 2000 || r1.Parsed.Resolution != "2160p" || r1.Parsed.Source != "REMUX" {
		t.Fatalf("expected high-scoring 4k remux, got %+v", r1)
	}

	r2 := Score("Severance.S02E04.1080p.ATVP.WEB-DL.DDP5.1.AV1-NTb.mkv", 900*1024*1024, bySlug["compact-hevc-av1"])
	if r2.Rejected || r2.Parsed.MediaType != "tv" || r2.Parsed.Season != 2 || r2.Parsed.Episode != 4 || r2.Parsed.Codec != "AV1" {
		t.Fatalf("expected valid AV1 TV episode, got %+v", r2)
	}

	r3 := Score("New.Movie.2026.1080p.HDCAM.x264-FAKE.mkv", 1500*1024*1024, bySlug["balanced-1080p"])
	if !r3.Rejected {
		t.Fatalf("expected CAM release to be rejected, got %+v", r3)
	}
}

func TestRulesAndSizeGuardrails(t *testing.T) {
	prof := DefaultProfiles()[0] // balanced-1080p: MaxSizeGB=18, MinSizeGB=0.8
	rules := DefaultRules()      // MinSeeders=2, Blocked=KORSUB/HC, Preferred=FraMeSToR/NTb

	// Oversized movie rejected
	big := ScoreWithRules("Oppenheimer.2023.1080p.BluRay.HEVC-NTb.mkv", 25*1024*1024*1024, 20, prof, rules)
	if !big.Rejected {
		t.Fatalf("expected 25GB movie to exceed 18GB cap, got %+v", big)
	}

	// Low seeders rejected
	lowSeed := ScoreWithRules("Oppenheimer.2023.1080p.BluRay.HEVC-NTb.mkv", 8*1024*1024*1024, 1, prof, rules)
	if !lowSeed.Rejected {
		t.Fatalf("expected 1 seeder to fail min 2 seeders, got %+v", lowSeed)
	}

	// Blocked keyword rejected
	blocked := ScoreWithRules("Korean.Thriller.2024.1080p.KORSUB.WEBRip.HEVC-GRP.mkv", 4*1024*1024*1024, 50, prof, rules)
	if !blocked.Rejected {
		t.Fatalf("expected KORSUB release to be rejected, got %+v", blocked)
	}

	// Preferred group gets bonus and passes
	good := ScoreWithRules("Oppenheimer.2023.1080p.BluRay.HEVC-NTb.mkv", 8*1024*1024*1024, 40, prof, rules)
	if good.Rejected || good.Score < 1500 {
		t.Fatalf("expected preferred NTb release to pass with bonus, got %+v", good)
	}
}

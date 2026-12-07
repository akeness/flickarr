package subtitles

import (
	"strings"
	"testing"
)

func TestCleanAdsAndHI(t *testing.T) {
	sample := `1
00:00:01,000 --> 00:00:04,000
Advertise your product or brand here
contact www.OpenSubtitles.org today

2
00:00:05,000 --> 00:00:07,500
[door slams]
JOHN: We need to leave now.

3
00:00:08,000 --> 00:00:10,000
♪ dramatic music playing ♪

4
00:00:11,000 --> 00:00:13,500
Everything is ready.

5
00:00:14,000 --> 00:00:17,000
Synced and corrected by SceneGroup - Downloaded from YTS.mx
`

	// Ads only (keep HI)
	res1 := Clean(sample, CleanOptions{RemoveAds: true, StripHI: false, NormalizeUTF8: true})
	if res1.OriginalCues != 5 || res1.RemovedCues != 2 || res1.KeptCues != 3 {
		t.Fatalf("expected 2 ad cues removed, got %+v", res1)
	}
	if strings.Contains(res1.Cleaned, "OpenSubtitles") || strings.Contains(res1.Cleaned, "YTS") {
		t.Fatalf("ads should have been removed: %s", res1.Cleaned)
	}

	// Ads + HI stripped
	res2 := Clean(sample, CleanOptions{RemoveAds: true, StripHI: true, NormalizeUTF8: true})
	if res2.KeptCues != 2 || res2.RemovedCues != 3 {
		t.Fatalf("expected 3 cues removed with StripHI, got %+v", res2)
	}
	if strings.Contains(res2.Cleaned, "[door slams]") || strings.Contains(res2.Cleaned, "JOHN:") || strings.Contains(res2.Cleaned, "♪") {
		t.Fatalf("HI tags should have been stripped: %s", res2.Cleaned)
	}
	if !strings.Contains(res2.Cleaned, "We need to leave now.") || !strings.Contains(res2.Cleaned, "Everything is ready.") {
		t.Fatalf("dialogue missing after clean: %s", res2.Cleaned)
	}
}

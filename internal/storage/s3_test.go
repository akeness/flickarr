package storage

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/akeness/flickarr/internal/db"
)

func TestResolveS3EndpointAndSign(t *testing.T) {
	ep := ResolveS3Endpoint("r2", "", "abc123account", "")
	if ep != "https://abc123account.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected R2 endpoint: %s", ep)
	}
	req, _ := http.NewRequest("GET", ep+"/", nil)
	SignS3Request(req, "AKIAEXAMPLE", "SECRETEXAMPLE", "auto", time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	auth := req.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/20261207/auto/s3/aws4_request") {
		t.Fatalf("unexpected SigV4 auth header: %s", auth)
	}
	if req.Header.Get("X-Amz-Content-Sha256") != "UNSIGNED-PAYLOAD" {
		t.Fatalf("missing UNSIGNED-PAYLOAD header")
	}
}

func TestBuildPublicURL(t *testing.T) {
	u := BuildPublicURL(db.StorageTarget{
		Provider:  "r2",
		PublicURL: "https://cdn.example.com",
		Bucket:    "media",
	}, "movies/Dune Part Two (2024).mkv")
	if u != "https://cdn.example.com/movies/Dune%20Part%20Two%20%282024%29.mkv" {
		t.Fatalf("unexpected public URL: %s", u)
	}
}

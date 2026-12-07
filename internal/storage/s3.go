package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

// ResolveS3Endpoint returns the canonical S3-compatible endpoint URL for R2, B2, or custom S3 providers.
func ResolveS3Endpoint(provider, endpoint, accountID, region string) string {
	ep := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if ep != "" {
		if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
			ep = "https://" + ep
		}
		return ep
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "r2":
		acct := strings.TrimSpace(accountID)
		if acct != "" {
			return fmt.Sprintf("https://%s.r2.cloudflarestorage.com", acct)
		}
	case "b2":
		reg := strings.TrimSpace(region)
		if reg == "" {
			reg = "us-west-004"
		}
		return fmt.Sprintf("https://s3.%s.backblazeb2.com", reg)
	case "s3":
		reg := strings.TrimSpace(region)
		if reg == "" {
			reg = "us-east-1"
		}
		return fmt.Sprintf("https://s3.%s.amazonaws.com", reg)
	}
	return ""
}

func ResolveS3Region(provider, region string) string {
	r := strings.TrimSpace(region)
	if r != "" {
		return r
	}
	if strings.EqualFold(provider, "r2") {
		return "auto"
	}
	return "us-east-1"
}

// SignS3Request applies AWS Signature Version 4 (UNSIGNED-PAYLOAD for streaming support) to an HTTP request.
func SignS3Request(req *http.Request, accessKey, secretKey, region string, now time.Time) {
	if region == "" {
		region = "auto"
	}
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	payloadHash := "UNSIGNED-PAYLOAD"

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalURI := encodeS3Path(req.URL.Path)
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := encodeS3Query(req.URL.Query())

	headerMap := map[string]string{
		"host":                 strings.ToLower(req.URL.Host),
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		headerMap["content-type"] = strings.TrimSpace(ct)
	}
	keys := make([]string, 0, len(headerMap))
	for k := range headerMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var canonHeaders strings.Builder
	for _, k := range keys {
		canonHeaders.WriteString(k)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(headerMap[k])
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(keys, ";")

	canonicalReq := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	crHash := sha256Hex([]byte(canonicalReq))
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		crHash,
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", authHeader)
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func encodeS3Path(p string) string {
	if p == "" || p == "/" {
		return "/"
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = awsURIEncode(seg)
	}
	res := strings.Join(parts, "/")
	if !strings.HasPrefix(res, "/") {
		res = "/" + res
	}
	return res
}

func encodeS3Query(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var pairs []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			pairs = append(pairs, awsURIEncode(k)+"="+awsURIEncode(v))
		}
	}
	return strings.Join(pairs, "&")
}

func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ListBuckets calls S3 GET / to list all accessible buckets on Cloudflare R2, Backblaze B2, Wasabi, MinIO, or AWS S3.
func ListBuckets(endpoint, region, accessKey, secretKey string) ([]string, int64, error) {
	if endpoint == "" || accessKey == "" || secretKey == "" {
		return nil, 0, fmt.Errorf("endpoint, accessKey, and secretKey are required")
	}
	start := time.Now()
	req, err := http.NewRequest("GET", strings.TrimRight(endpoint, "/")+"/", nil)
	if err != nil {
		return nil, 0, err
	}
	SignS3Request(req, accessKey, secretKey, region, time.Now())
	hc := &http.Client{Timeout: 12 * time.Second}
	resp, err := hc.Do(req)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return nil, lat, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if resp.StatusCode >= 400 {
		return nil, lat, fmt.Errorf("HTTP %d: %s", resp.StatusCode, extractS3Error(body))
	}
	var doc struct {
		Buckets []struct {
			Name string `xml:"Name"`
		} `xml:"Buckets>Bucket"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, lat, fmt.Errorf("invalid bucket XML response")
	}
	out := make([]string, 0, len(doc.Buckets))
	for _, b := range doc.Buckets {
		if b.Name != "" {
			out = append(out, b.Name)
		}
	}
	return out, lat, nil
}

// HeadBucket checks if a specific bucket exists and credentials can access it (works even for bucket-scoped R2 tokens!).
func HeadBucket(endpoint, region, accessKey, secretKey, bucket string) (int64, error) {
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return 0, fmt.Errorf("endpoint, bucket, accessKey, and secretKey are required")
	}
	start := time.Now()
	u := strings.TrimRight(endpoint, "/") + "/" + url.PathEscape(bucket)
	req, err := http.NewRequest("HEAD", u, nil)
	if err != nil {
		return 0, err
	}
	SignS3Request(req, accessKey, secretKey, region, time.Now())
	hc := &http.Client{Timeout: 10 * time.Second}
	resp, err := hc.Do(req)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return lat, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return lat, fmt.Errorf("bucket access failed (HTTP %d)", resp.StatusCode)
	}
	return lat, nil
}

// CreateBucket creates a new bucket on R2/S3-compatible endpoints.
func CreateBucket(endpoint, region, accessKey, secretKey, bucket string) error {
	bucket = strings.ToLower(strings.TrimSpace(bucket))
	if bucket == "" {
		return fmt.Errorf("bucket name is required")
	}
	u := strings.TrimRight(endpoint, "/") + "/" + url.PathEscape(bucket)
	req, err := http.NewRequest("PUT", u, nil)
	if err != nil {
		return err
	}
	SignS3Request(req, accessKey, secretKey, region, time.Now())
	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("create bucket failed (HTTP %d): %s", resp.StatusCode, extractS3Error(body))
	}
	return nil
}

type progressReader struct {
	r          io.Reader
	total      int64
	sent       int64
	lastEmit   time.Time
	onProgress func(sent, total int64)
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.sent += int64(n)
		if pr.onProgress != nil && (time.Since(pr.lastEmit) >= 150*time.Millisecond || pr.sent >= pr.total) {
			pr.lastEmit = time.Now()
			pr.onProgress(pr.sent, pr.total)
		}
	}
	return n, err
}

// UploadFileS3 streams a local file directly to R2/B2/S3 without loading it into RAM.
func UploadFileS3(endpoint, region, accessKey, secretKey, bucket, objectKey, localPath string, onProgress func(sent, total int64)) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	cleanKey := strings.TrimLeft(path.Clean("/"+objectKey), "/")
	u := strings.TrimRight(endpoint, "/") + "/" + url.PathEscape(bucket) + "/" + encodeS3Path(cleanKey)[1:]
	pr := &progressReader{r: f, total: st.Size(), onProgress: onProgress}
	req, err := http.NewRequest("PUT", u, pr)
	if err != nil {
		return err
	}
	req.ContentLength = st.Size()
	req.Header.Set("Content-Type", "application/octet-stream")
	SignS3Request(req, accessKey, secretKey, region, time.Now())

	hc := &http.Client{Timeout: 0} // streaming upload — no artificial 15s cutoff
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("upload failed (HTTP %d): %s", resp.StatusCode, extractS3Error(body))
	}
	if onProgress != nil {
		onProgress(st.Size(), st.Size())
	}
	return nil
}

func extractS3Error(body []byte) string {
	var e struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if xml.Unmarshal(body, &e) == nil && (e.Code != "" || e.Message != "") {
		if e.Message != "" {
			return e.Code + ": " + e.Message
		}
		return e.Code
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 140 {
		s = s[:140]
	}
	return s
}

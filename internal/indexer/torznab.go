package indexer

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/parser"
)

type SearchResult struct {
	IndexerName string             `json:"indexerName"`
	Protocol    string             `json:"protocol"`
	Title       string             `json:"title"`
	DownloadURL string             `json:"downloadUrl"`
	InfoURL     string             `json:"infoUrl,omitempty"`
	SizeBytes   int64              `json:"sizeBytes"`
	Seeders     int                `json:"seeders"`
	Peers       int                `json:"peers"`
	PublishedAt string             `json:"publishedAt,omitempty"`
	Score       parser.ScoreResult `json:"score"`
}

type rssDoc struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Comments    string `xml:"comments"`
	PubDate     string `xml:"pubDate"`
	Size        int64  `xml:"size"`
	Enclosure   struct {
		URL    string `xml:"url,attr"`
		Length int64  `xml:"length,attr"`
	} `xml:"enclosure"`
	Attrs []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

func SearchAll(indexers []db.Indexer, query, mediaType string, profile parser.ProfileWeights, rules parser.ReleaseRules) []SearchResult {
	client := &http.Client{Timeout: 12 * time.Second}
	results := []SearchResult{}
	tParam := "movie"
	if mediaType == "tv" {
		tParam = "tvsearch"
	}

	for _, idx := range indexers {
		if !idx.Enabled || strings.TrimSpace(idx.URL) == "" {
			continue
		}
		items, err := querySingle(client, idx, tParam, query)
		if err != nil {
			continue
		}
		for _, it := range items {
			dl := it.Enclosure.URL
			if dl == "" {
				dl = it.Link
			}
			sz := it.Size
			if sz == 0 {
				sz = it.Enclosure.Length
			}
			seeders, peers := 0, 0
			for _, a := range it.Attrs {
				switch strings.ToLower(a.Name) {
				case "seeders":
					seeders, _ = strconv.Atoi(a.Value)
				case "peers":
					peers, _ = strconv.Atoi(a.Value)
				case "size":
					if sz == 0 {
						sz, _ = strconv.ParseInt(a.Value, 10, 64)
					}
				}
			}
			scored := parser.ScoreWithRules(it.Title, sz, seeders, profile, rules)
			results = append(results, SearchResult{
				IndexerName: idx.Name,
				Protocol:    idx.Protocol,
				Title:       it.Title,
				DownloadURL: dl,
				InfoURL:     it.Comments,
				SizeBytes:   sz,
				Seeders:     seeders,
				Peers:       peers,
				PublishedAt: it.PubDate,
				Score:       scored,
			})
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score.Rejected != results[j].Score.Rejected {
			return !results[i].Score.Rejected
		}
		if results[i].Score.Score != results[j].Score.Score {
			return results[i].Score.Score > results[j].Score.Score
		}
		return results[i].Seeders > results[j].Seeders
	})
	return results
}

func TestIndexer(idx db.Indexer) error {
	client := &http.Client{Timeout: 8 * time.Second}
	base := strings.TrimRight(strings.TrimSpace(idx.URL), "/")
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	u := fmt.Sprintf("%s%st=caps&apikey=%s", base, sep, url.QueryEscape(idx.APIKey))
	resp, err := client.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func querySingle(client *http.Client, idx db.Indexer, tParam, q string) ([]rssItem, error) {
	base := strings.TrimRight(strings.TrimSpace(idx.URL), "/")
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	u := fmt.Sprintf("%s%st=%s&q=%s&apikey=%s", base, sep, url.QueryEscape(tParam), url.QueryEscape(q), url.QueryEscape(idx.APIKey))
	resp, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var doc rssDoc
	if err := xml.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	return doc.Channel.Items, nil
}

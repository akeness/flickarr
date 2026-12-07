package detect

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Service struct {
	Category string `json:"category"` // server | client | indexer
	Kind     string `json:"kind"`     // jellyfin | emby | plex | qbittorrent | sabnzbd | prowlarr | jackett
	Name     string `json:"name"`
	URL      string `json:"url"`
	Version  string `json:"version,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Via      string `json:"via"` // localhost | docker-host | docker-dns | lan-udp
}

type probeTarget struct {
	host string
	via  string
}

// Scan probes localhost, Docker host gateway, common Docker Compose service names,
// and optional Jellyfin/Emby LAN UDP broadcast to auto-detect sibling media apps.
func Scan() []Service {
	targets := candidateHosts()
	client := &http.Client{Timeout: 2500 * time.Millisecond}

	var mu sync.Mutex
	found := []Service{}
	seen := map[string]bool{}
	add := func(s Service) {
		key := s.Kind + "|" + strings.ToLower(strings.TrimRight(s.URL, "/"))
		mu.Lock()
		defer mu.Unlock()
		if seen[key] {
			return
		}
		seen[key] = true
		found = append(found, s)
	}

	var wg sync.WaitGroup

	// 1. Probe generic host targets across standard ports
	for _, t := range targets {
		t := t
		// Jellyfin / Emby (:8096)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probeJellyfinEmby(client, fmt.Sprintf("http://%s:8096", t.host), t.via); ok {
				add(s)
			}
		}()
		// Plex (:32400)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probePlex(client, fmt.Sprintf("http://%s:32400", t.host), t.via); ok {
				add(s)
			}
		}()
		// qBittorrent (:8080, :8081, :8082)
		for _, port := range []int{8080, 8081, 8082} {
			port := port
			wg.Add(1)
			go func() {
				defer wg.Done()
				if s, ok := probeQBit(client, fmt.Sprintf("http://%s:%d", t.host, port), t.via); ok {
					add(s)
				}
			}()
		}
		// SABnzbd (:8080, :8085)
		for _, port := range []int{8080, 8085} {
			port := port
			wg.Add(1)
			go func() {
				defer wg.Done()
				if s, ok := probeSAB(client, fmt.Sprintf("http://%s:%d", t.host, port), t.via); ok {
					add(s)
				}
			}()
		}
		// Prowlarr (:9696)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probeProwlarr(client, fmt.Sprintf("http://%s:9696", t.host), t.via); ok {
				add(s)
			}
		}()
		// Jackett (:9117)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probeJackett(client, fmt.Sprintf("http://%s:9117", t.host), t.via); ok {
				add(s)
			}
		}()
		// Radarr (:7878) & Sonarr (:8989) for 1-click migration
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probeArr(client, fmt.Sprintf("http://%s:7878", t.host), "radarr", t.via); ok {
				add(s)
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, ok := probeArr(client, fmt.Sprintf("http://%s:8989", t.host), "sonarr", t.via); ok {
				add(s)
			}
		}()
	}

	// 2. Probe standard Docker Compose container DNS aliases on shared bridge networks
	dockerProbes := []struct {
		host string
		fn   func(*http.Client, string, string) (Service, bool)
		port int
	}{
		{"jellyfin", probeJellyfinEmby, 8096},
		{"emby", probeJellyfinEmby, 8096},
		{"plex", probePlex, 32400},
		{"qbittorrent", probeQBit, 8080},
		{"sabnzbd", probeSAB, 8080},
		{"prowlarr", probeProwlarr, 9696},
		{"jackett", probeJackett, 9117},
		{"radarr", func(c *http.Client, u, v string) (Service, bool) { return probeArr(c, u, "radarr", v) }, 7878},
		{"sonarr", func(c *http.Client, u, v string) (Service, bool) { return probeArr(c, u, "sonarr", v) }, 8989},
	}
	for _, dp := range dockerProbes {
		dp := dp
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := net.LookupHost(dp.host); err != nil {
				return
			}
			if s, ok := dp.fn(client, fmt.Sprintf("http://%s:%d", dp.host, dp.port), "docker-dns"); ok {
				add(s)
			}
		}()
	}

	// 3. Fast LAN UDP broadcast for Jellyfin/Emby (:7359)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, s := range discoverJellyfinUDP() {
			add(s)
		}
	}()

	wg.Wait()
	return found
}

func candidateHosts() []probeTarget {
	out := []probeTarget{{host: "127.0.0.1", via: "localhost"}}
	seen := map[string]bool{"127.0.0.1": true}
	if _, err := net.LookupHost("host.docker.internal"); err == nil {
		out = append(out, probeTarget{host: "host.docker.internal", via: "docker-host"})
		seen["host.docker.internal"] = true
	}
	if gw := linuxDefaultGateway(); gw != "" && !seen[gw] {
		out = append(out, probeTarget{host: gw, via: "docker-host"})
		seen[gw] = true
	}
	return out
}

func linuxDefaultGateway() string {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 3 && fields[1] == "00000000" {
			v, err := strconv.ParseUint(fields[2], 16, 32)
			if err != nil || v == 0 {
				continue
			}
			return fmt.Sprintf("%d.%d.%d.%d", byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		}
	}
	return ""
}

func probeJellyfinEmby(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/System/Info/Public")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Service{}, false
	}
	var info struct {
		ServerName  string `json:"ServerName"`
		Version     string `json:"Version"`
		ProductName string `json:"ProductName"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&info) != nil {
		return Service{}, false
	}
	if info.ServerName == "" && info.ProductName == "" {
		return Service{}, false
	}
	kind := "jellyfin"
	if strings.Contains(strings.ToLower(info.ProductName), "emby") {
		kind = "emby"
	}
	name := info.ServerName
	if name == "" {
		name = strings.ToUpper(kind[:1]) + kind[1:]
	}
	return Service{
		Category: "server",
		Kind:     kind,
		Name:     name,
		URL:      baseURL,
		Version:  info.Version,
		Detail:   info.ProductName,
		Via:      via,
	}, true
}

func probePlex(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/identity")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Service{}, false
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	body := string(b)
	if !strings.Contains(body, "machineIdentifier") {
		return Service{}, false
	}
	ver := extractXMLAttr(body, "version")
	return Service{
		Category: "server",
		Kind:     "plex",
		Name:     "Plex Media Server",
		URL:      baseURL,
		Version:  ver,
		Detail:   "Plex HTTP Identity",
		Via:      via,
	}, true
}

func probeQBit(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/api/v2/app/webapiVersion")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	ver := strings.TrimSpace(string(b))
	if resp.StatusCode == 200 && len(ver) > 0 && len(ver) < 24 && strings.Contains(ver, ".") {
		return Service{
			Category: "client",
			Kind:     "qbittorrent",
			Name:     "qBittorrent",
			URL:      baseURL,
			Version:  "WebAPI " + ver,
			Via:      via,
		}, true
	}
	if resp.StatusCode == 403 {
		// Verify WebUI root mentions qBittorrent so we don't misidentify unrelated 403 services
		if r2, err2 := c.Get(baseURL + "/"); err2 == nil {
			defer r2.Body.Close()
			html, _ := io.ReadAll(io.LimitReader(r2.Body, 8192))
			if strings.Contains(strings.ToLower(string(html)), "qbittorrent") {
				return Service{
					Category: "client",
					Kind:     "qbittorrent",
					Name:     "qBittorrent",
					URL:      baseURL,
					Detail:   "WebUI (auth required)",
					Via:      via,
				}, true
			}
		}
	}
	return Service{}, false
}

func probeSAB(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/api?mode=version&output=json")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Service{}, false
	}
	var out struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out) != nil || out.Version == "" {
		return Service{}, false
	}
	return Service{
		Category: "client",
		Kind:     "sabnzbd",
		Name:     "SABnzbd",
		URL:      baseURL,
		Version:  out.Version,
		Via:      via,
	}, true
}

func probeProwlarr(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/initialize.json")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Service{}, false
	}
	var out struct {
		AppName      string `json:"appName"`
		InstanceName string `json:"instanceName"`
		APIRoot      string `json:"apiRoot"`
		Version      string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out) != nil {
		return Service{}, false
	}
	label := out.InstanceName
	if label == "" {
		label = out.AppName
	}
	if !strings.Contains(strings.ToLower(label), "prowlarr") && out.APIRoot != "/api/v1" {
		return Service{}, false
	}
	if label == "" {
		label = "Prowlarr"
	}
	return Service{
		Category: "indexer",
		Kind:     "prowlarr",
		Name:     label,
		URL:      baseURL,
		Version:  out.Version,
		Detail:   "Torznab/Newznab Indexer Manager",
		Via:      via,
	}, true
}

func probeJackett(c *http.Client, baseURL, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/UI/Login")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if strings.Contains(strings.ToLower(string(b)), "jackett") {
		return Service{
			Category: "indexer",
			Kind:     "jackett",
			Name:     "Jackett",
			URL:      baseURL,
			Detail:   "Torznab Proxy",
			Via:      via,
		}, true
	}
	return Service{}, false
}

func probeArr(c *http.Client, baseURL, expectedKind, via string) (Service, bool) {
	resp, err := c.Get(baseURL + "/initialize.json")
	if err != nil {
		return Service{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Service{}, false
	}
	var out struct {
		AppName      string `json:"appName"`
		InstanceName string `json:"instanceName"`
		APIRoot      string `json:"apiRoot"`
		Version      string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&out) != nil {
		return Service{}, false
	}
	label := out.InstanceName
	if label == "" {
		label = out.AppName
	}
	// Match by instanceName/appName OR standard *arr /api/v3 on the expected port
	if !strings.Contains(strings.ToLower(label), expectedKind) && out.APIRoot != "/api/v3" {
		return Service{}, false
	}
	if label == "" {
		label = strings.ToUpper(expectedKind[:1]) + expectedKind[1:]
	}
	return Service{
		Category: "migrate",
		Kind:     expectedKind,
		Name:     label,
		URL:      baseURL,
		Version:  out.Version,
		Detail:   "Ready for 1-click library migration",
		Via:      via,
	}, true
}

func discoverJellyfinUDP() []Service {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(900 * time.Millisecond))

	dst := &net.UDPAddr{IP: net.IPv4bcast, Port: 7359}
	_, _ = conn.WriteTo([]byte("who is JellyfinServer?"), dst)
	_, _ = conn.WriteTo([]byte("who is EmbyServer?"), dst)

	out := []Service{}
	buf := make([]byte, 2048)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			break
		}
		var payload struct {
			Address string `json:"Address"`
			Name    string `json:"Name"`
		}
		if json.Unmarshal(buf[:n], &payload) == nil && payload.Address != "" {
			kind := "jellyfin"
			if strings.Contains(strings.ToLower(payload.Name), "emby") {
				kind = "emby"
			}
			out = append(out, Service{
				Category: "server",
				Kind:     kind,
				Name:     payload.Name,
				URL:      strings.TrimRight(payload.Address, "/"),
				Detail:   "LAN UDP Broadcast",
				Via:      "lan-udp",
			})
		}
	}
	return out
}

func extractXMLAttr(xmlStr, attr string) string {
	needle := attr + `="`
	idx := strings.Index(xmlStr, needle)
	if idx < 0 {
		return ""
	}
	rest := xmlStr[idx+len(needle):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

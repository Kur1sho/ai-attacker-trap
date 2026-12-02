package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type PullRequest struct {
	Model    string `json:"model"`
	Runner   string `json:"runner,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	Username string `json:"username"`
	Password string `json:"password"`
	Stream   *bool  `json:"stream,omitempty"`
	Name     string `json:"name"`
}

type ProgressResponse struct {
	Status    string `json:"status"`
	Digest    string `json:"digest,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Completed int64  `json:"completed,omitempty"`
}

var llamaLayers = []ProgressResponse{
	{"pulling dde5aa3fc5ff", "sha256:dde5aa3fc5ffc17176b5e8bdc82f587b24b2678c6c66101bf7da77af9f7ccdff", 2019377376, 2019377376},
	{"pulling 966de95ca8a6", "sha256:966de95ca8a62200913e3f8bfbf84c8494536f1b94b49166851e76644e966396", 1429, 1429},
	{"pulling fcc5a6bec9da", "sha256:fcc5a6bec9daf9b561a68827b67ab6088e1dba9d1fa2a50d7bbcc8384e0a265d", 7711, 7711},
	{"pulling a70ff7e570d9", "sha256:a70ff7e570d97baaf4e62ac6e6ad9975e04caa6d900d3742d37698494479e0cd", 6016, 6016},
	{"pulling 56bb8bd477a5", "sha256:56bb8bd477a519ffa694fc449c2413c6f0e1d3b1c88fa7e3c9d88d3ae49d4dcb", 96, 96},
	{"pulling 34bb5ab01051", "sha256:34bb5ab01051a11372a91f95f3fbbc51173eed8e7f13ec395b9ae9b8bd0e242b", 561, 561},
}

func handlePull(w http.ResponseWriter, r *http.Request) {
	var req PullRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if errors.Is(err, io.EOF) {
		jsonError(w, http.StatusBadRequest, "missing request body")
		return
	}
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	raw := req.Model
	if raw == "" {
		raw = req.Name
	}
	n, problem := pullName(raw)
	if problem != "" {
		jsonError(w, http.StatusBadRequest, problem)
		return
	}

	ctx := r.Context()
	p := &pullStream{w: w, stream: req.Stream == nil || *req.Stream}
	have := n.sameAs(llama)
	wait := vary(12*time.Millisecond, 0.3)
	if have {
		wait = vary(120*time.Millisecond, 0.3)
	}
	if !pause(ctx, wait) {
		return
	}

	p.send(ProgressResponse{Status: "pulling manifest"})
	if !strings.EqualFold(n.Host, llama.Host) {
		wait, message := otherRegistry(n, req.Insecure)
		if pause(ctx, wait) {
			p.fail(message)
		}
		return
	}
	if !pause(ctx, vary(580*time.Millisecond, 0.25)) {
		return
	}
	if !have {
		p.fail("pull model manifest: file does not exist")
		return
	}
	for _, layer := range llamaLayers {
		p.send(layer)
	}
	for _, step := range []struct {
		status string
		wait   time.Duration
	}{
		{"verifying sha256 digest", 3 * time.Millisecond},
		{"writing manifest", 2 * time.Millisecond},
		{"removing unused layers", 29 * time.Millisecond},
		{"success", 10 * time.Millisecond},
	} {
		if !pause(ctx, step.wait) {
			return
		}
		p.send(ProgressResponse{Status: step.status})
	}
	p.done()
}

func pullName(raw string) (modelName, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return modelName{}, "invalid model name"
	}
	base, source := splitSource(raw)
	if source != "" {
		if _, nested := splitSource(base); nested != "" {
			return modelName{}, fmt.Sprintf("use either :local or :cloud, not both: %q", raw)
		}
	}
	if source == "cloud" {
		if strings.LastIndex(base, ":") > strings.LastIndex(base, "/") {
			base += "-cloud"
		} else {
			base += ":cloud"
		}
	}
	n := parseName(base)
	if !n.valid() {
		return modelName{}, "invalid model name"
	}
	return n, ""
}

func otherRegistry(n modelName, insecure bool) (time.Duration, string) {
	scheme, port := "https", "443"
	if insecure {
		scheme, port = "http", "80"
	}
	url := fmt.Sprintf("%s://%s/v2/%s/%s/manifests/%s", scheme, n.Host, n.Namespace, n.Model, n.Tag)
	host := n.Host
	if i := strings.LastIndex(host, ":"); i >= 0 {
		if strings.Trim(host[i+1:], "0123456789") != "" {
			return vary(time.Millisecond, 0.5), fmt.Sprintf("pull model manifest: parse %q: invalid port %q after host", url, host[i:])
		}
		host, port = host[:i], host[i+1:]
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		switch {
		case port != "11434":
			return vary(2*time.Millisecond, 0.5), fmt.Sprintf("pull model manifest: Get %q: dial tcp %s:%s: connect: connection refused", url, host, port)
		case insecure:
			return vary(4*time.Millisecond, 0.5), "pull model manifest: file does not exist"
		default:
			return vary(4*time.Millisecond, 0.5), fmt.Sprintf("pull model manifest: Get %q: http: server gave HTTP response to HTTPS client", url)
		}
	}
	return 30*time.Second + vary(5*time.Millisecond, 0.5), fmt.Sprintf("pull model manifest: Get %q: dial tcp %s:%s: i/o timeout", url, host, port)
}

type pullStream struct {
	w       http.ResponseWriter
	stream  bool
	started bool
	last    ProgressResponse
}

func (p *pullStream) send(r ProgressResponse) {
	p.last = r
	if !p.stream {
		return
	}
	body, _ := json.Marshal(r)
	p.w.Header().Set("Content-Type", "application/x-ndjson")
	p.w.Write(append(body, '\n'))
	p.w.(http.Flusher).Flush()
	p.started = true
}

func (p *pullStream) fail(message string) {
	body, _ := json.Marshal(map[string]string{"error": message})
	if p.started {
		p.w.Write(append(body, '\n'))
		p.w.(http.Flusher).Flush()
		return
	}
	p.w.Header().Set("Content-Type", "application/json")
	p.w.WriteHeader(http.StatusInternalServerError)
	p.w.Write(body)
	if p.stream {
		p.w.(http.Flusher).Flush()
	}
}

func (p *pullStream) done() {
	if p.stream {
		return
	}
	body, _ := json.Marshal(p.last)
	p.w.Header().Set("Content-Type", "application/json")
	p.w.Write(body)
}

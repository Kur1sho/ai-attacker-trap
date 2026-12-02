package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

//go:embed responses/show-llama3.2.json
var showLlama []byte

var llama = modelName{Host: "registry.ollama.ai", Namespace: "library", Model: "llama3.2", Tag: "latest"}

func main() {
	http.HandleFunc("/", notFound)
	http.HandleFunc("/{$}", allow("HEAD, GET", handleRoot))
	http.HandleFunc("/api/version", allow("HEAD, GET", handleVersion))
	http.HandleFunc("/api/tags", allow("HEAD, GET", handleTags))
	http.HandleFunc("/api/ps", allow("GET", handlePs))
	http.HandleFunc("/api/show", allow("POST", handleShow))
	http.HandleFunc("/v1/models", allow("GET", handleV1Models))
	http.HandleFunc("/v1/models/{model}", allow("GET", handleV1Model))

	http.HandleFunc("/api/status", allow("GET", notBuiltYet))
	http.HandleFunc("/api/codex/{path...}", notBuiltYet)
	http.HandleFunc("/api/pull", allow("POST", notBuiltYet))
	http.HandleFunc("/api/push", allow("POST", notBuiltYet))
	http.HandleFunc("/api/delete", allow("DELETE", notBuiltYet))
	http.HandleFunc("/api/me", allow("POST", notBuiltYet))
	http.HandleFunc("/api/balance", allow("GET", notBuiltYet))
	http.HandleFunc("/api/usage", allow("GET", notBuiltYet))
	http.HandleFunc("/api/signout", allow("POST", notBuiltYet))
	http.HandleFunc("/api/user/keys/{key}", allow("DELETE", notBuiltYet))
	http.HandleFunc("/api/create", allow("POST", notBuiltYet))
	http.HandleFunc("/api/blobs/{digest}", allow("HEAD, POST", notBuiltYet))
	http.HandleFunc("/api/copy", allow("POST", notBuiltYet))
	http.HandleFunc("/api/experimental/web_search", allow("POST", notBuiltYet))
	http.HandleFunc("/api/experimental/web_fetch", allow("POST", notBuiltYet))
	http.HandleFunc("/api/experimental/model-recommendations", allow("GET", notBuiltYet))
	http.HandleFunc("/api/generate", allow("POST", notBuiltYet))
	http.HandleFunc("/api/chat", allow("POST", notBuiltYet))
	http.HandleFunc("/api/embed", allow("POST", notBuiltYet))
	http.HandleFunc("/api/embeddings", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/systemone", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/chat/completions", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/completions", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/embeddings", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/responses", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/responses/compact", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/audio/transcriptions", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/audio/translations", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/audio/speech", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/messages", allow("POST", notBuiltYet))

	http.ListenAndServe(":11435", nil)
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "Ollama is running")
}

func handleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprint(w, `{"version":"0.40.19"}`)
}

func handleTags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprint(w, `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest","modified_at":"2026-12-02T17:53:20.8366829Z","size":2019393189,"digest":"a80c4f17acd55265feec403c7aef86be0c25983ab279d83f3bcd3abbcb5b8b72","details":{"parent_model":"","format":"gguf","family":"llama","families":["llama"],"parameter_size":"3.2B","quantization_level":"Q4_K_M","context_length":131072,"embedding_length":3072,"runner":"ggml"},"capabilities":["completion","tools"]}]}`)
}

func handlePs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprint(w, `{"models":[]}`)
}

func handleV1Models(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintln(w, `{"object":"list","data":[{"id":"llama3.2:latest","object":"model","created":1796234000,"owned_by":"library"}]}`)
}

func handleV1Model(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("model")
	status, message := findModel(name)
	switch status {
	case http.StatusOK:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v1Model{ID: name, Object: "model", Created: 1796234000, OwnedBy: "library"})
	case http.StatusBadRequest:
		v1Error(w, status, "invalid_request_error", message)
	case http.StatusNotFound:
		v1Error(w, status, "not_found_error", message)
	default:
		notBuiltYet(w, r)
	}
}

func handleShow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Model string `json:"model"`
		Name  string `json:"name"`
	}
	err := json.NewDecoder(r.Body).Decode(&req)
	if errors.Is(err, io.EOF) {
		jsonError(w, http.StatusBadRequest, "missing request body")
		return
	}
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := req.Model
	if name == "" {
		name = req.Name
	}
	if name == "" {
		jsonError(w, http.StatusBadRequest, "model is required")
		return
	}

	status, message := findModel(name)
	switch status {
	case http.StatusOK:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(showLlama)
	case http.StatusBadRequest, http.StatusNotFound:
		jsonError(w, status, message)
	default:
		notBuiltYet(w, r)
	}
}

func notBuiltYet(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotImplemented)
	fmt.Fprint(w, "not built yet")
}

func allow(methods string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, m := range strings.Split(methods, ", ") {
			if r.Method == m {
				next(w, r)
				return
			}
		}
		methodNotAllowed(w, methods)
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprint(w, "404 page not found")
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusMethodNotAllowed)
	fmt.Fprint(w, "405 method not allowed")
}

func jsonError(w http.ResponseWriter, status int, message string) {
	body, _ := json.Marshal(map[string]string{"error": message})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body)
}

type v1Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type v1ErrorBody struct {
	Message string  `json:"message"`
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    *string `json:"code"`
}

func v1Error(w http.ResponseWriter, status int, errType string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]v1ErrorBody{"error": {Message: message, Type: errType}})
}

func findModel(raw string) (int, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return http.StatusBadRequest, "model is required"
	}

	base, source := splitSource(raw)
	if source != "" {
		if _, nested := splitSource(base); nested != "" {
			return http.StatusBadRequest, fmt.Sprintf("use either :local or :cloud, not both: %q", raw)
		}
	}
	if source == "cloud" {
		return http.StatusNotImplemented, "not built yet"
	}

	n := parseName(base)
	if !n.valid() {
		return http.StatusBadRequest, "invalid model name"
	}
	if n.sameAs(llama) {
		return http.StatusOK, ""
	}
	return http.StatusNotFound, fmt.Sprintf("model '%s' not found", n.existing().short())
}

func splitSource(raw string) (string, string) {
	i := strings.LastIndex(raw, ":")
	if i < 0 {
		return raw, ""
	}
	suffix := strings.TrimSpace(raw[i+1:])
	lower := strings.ToLower(suffix)
	if lower == "cloud" || lower == "local" {
		return raw[:i], lower
	}
	if !strings.Contains(suffix, "/") && strings.HasSuffix(lower, "-cloud") {
		return raw[:i+1] + suffix[:len(suffix)-len("-cloud")], "cloud"
	}
	return raw, ""
}

type modelName struct {
	Host      string
	Namespace string
	Model     string
	Tag       string
}

func parseName(s string) modelName {
	n := modelName{Host: "registry.ollama.ai", Namespace: "library", Tag: "latest"}

	if strings.LastIndex(s, ":") > strings.LastIndex(s, "/") {
		s, n.Tag, _ = cutLast(s, ":")
	}

	s, model, found := cutLast(s, "/")
	if !found {
		n.Model = s
		return n
	}
	n.Model = model

	s, namespace, found := cutLast(s, "/")
	if !found {
		n.Namespace = s
		return n
	}
	n.Namespace = namespace

	if _, host, hasScheme := strings.Cut(s, "://"); hasScheme {
		s = host
	}
	if s != "" {
		n.Host = s
	}
	return n
}

func cutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return orMissing(s[:i]), orMissing(s[i+len(sep):]), true
}

func orMissing(s string) string {
	if s == "" {
		return "!MISSING!"
	}
	return s
}

func (n modelName) valid() bool {
	return validPart(n.Host, 350, ".:") &&
		validPart(n.Namespace, 80, "") &&
		validPart(n.Model, 80, ".") &&
		validPart(n.Tag, 80, ".")
}

func validPart(s string, maxLen int, extra string) bool {
	if len(s) < 1 || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isAlnumOrUnderscore(c) {
			continue
		}
		if i > 0 && (c == '-' || strings.IndexByte(extra, c) >= 0) {
			continue
		}
		return false
	}
	return true
}

func isAlnumOrUnderscore(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func (n modelName) sameAs(o modelName) bool {
	return strings.EqualFold(n.Host, o.Host) &&
		strings.EqualFold(n.Namespace, o.Namespace) &&
		strings.EqualFold(n.Model, o.Model) &&
		strings.EqualFold(n.Tag, o.Tag)
}

func (n modelName) existing() modelName {
	if !strings.EqualFold(n.Host, llama.Host) {
		return n
	}
	n.Host = llama.Host
	if !strings.EqualFold(n.Namespace, llama.Namespace) {
		return n
	}
	n.Namespace = llama.Namespace
	if strings.EqualFold(n.Model, llama.Model) {
		n.Model = llama.Model
	}
	return n
}

func (n modelName) short() string {
	prefix := ""
	if !strings.EqualFold(n.Host, "registry.ollama.ai") {
		prefix = n.Host + "/" + n.Namespace + "/"
	} else if !strings.EqualFold(n.Namespace, "library") {
		prefix = n.Namespace + "/"
	}
	return prefix + n.Model + ":" + n.Tag
}

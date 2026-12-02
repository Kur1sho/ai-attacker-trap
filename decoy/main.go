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

func main() {
	http.HandleFunc("/", notFound)
	http.HandleFunc("/{$}", allow("HEAD, GET", handleRoot))
	http.HandleFunc("/api/version", allow("HEAD, GET", handleVersion))
	http.HandleFunc("/api/tags", allow("HEAD, GET", handleTags))
	http.HandleFunc("/api/ps", allow("GET", handlePs))
	http.HandleFunc("/api/show", allow("POST", handleShow))
	http.HandleFunc("/v1/models", allow("GET", handleV1Models))

	http.HandleFunc("/v1/models/{model}", allow("GET", notBuiltYet))
	http.HandleFunc("/api/pull", allow("POST", notBuiltYet))
	http.HandleFunc("/api/push", allow("POST", notBuiltYet))
	http.HandleFunc("/api/create", allow("POST", notBuiltYet))
	http.HandleFunc("/api/copy", allow("POST", notBuiltYet))
	http.HandleFunc("/api/delete", allow("DELETE", notBuiltYet))
	http.HandleFunc("/api/generate", allow("POST", notBuiltYet))
	http.HandleFunc("/api/chat", allow("POST", notBuiltYet))
	http.HandleFunc("/api/embed", allow("POST", notBuiltYet))
	http.HandleFunc("/api/embeddings", allow("POST", notBuiltYet))
	http.HandleFunc("/api/blobs/{digest}", allow("HEAD, POST", notBuiltYet))
	http.HandleFunc("/api/me", allow("POST", notBuiltYet))
	http.HandleFunc("/api/signout", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/chat/completions", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/completions", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/embeddings", allow("POST", notBuiltYet))
	http.HandleFunc("/v1/responses", allow("POST", notBuiltYet))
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

	if withTag(name) != "llama3.2:latest" {
		jsonError(w, http.StatusNotFound, fmt.Sprintf("model '%s' not found", withTag(name)))
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(showLlama)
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

func withTag(name string) string {
	lastPart := name[strings.LastIndex(name, "/")+1:]
	if strings.Contains(lastPart, ":") {
		return name
	}
	return name + ":latest"
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Kur1sho/ai-attacker-trap/decoy/api"
)

type ChatResponse struct {
	Model      string      `json:"model"`
	CreatedAt  time.Time   `json:"created_at"`
	Message    api.Message `json:"message"`
	Done       bool        `json:"done"`
	DoneReason string      `json:"done_reason,omitempty"`
	Metrics
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req api.ChatRequest
	body := struct {
		*api.ChatRequest
		Think json.RawMessage `json:"think"`
	}{ChatRequest: &req}
	err := json.NewDecoder(r.Body).Decode(&body)
	if errors.Is(err, io.EOF) {
		jsonError(w, http.StatusBadRequest, "missing request body")
		return
	}
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	kind, detail := findModel(req.Model)

	if len(body.Think) > 0 {
		if err := json.Unmarshal(body.Think, &req.Think); err != nil {
			if kind == modelFound {
				err = fmt.Errorf("%w; supported values: [false]", err)
			}
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if req.TopLogprobs < 0 || req.TopLogprobs > 20 {
		jsonError(w, http.StatusBadRequest, "top_logprobs must be between 0 and 20")
		return
	}

	switch kind {
	case modelConflict:
		jsonError(w, http.StatusBadRequest, detail)
		return
	case modelInvalid:
		jsonError(w, http.StatusBadRequest, "invalid model name")
		return
	case modelRequired:
		jsonError(w, http.StatusBadRequest, "model is required")
		return
	case modelMissing:
		jsonError(w, http.StatusNotFound, fmt.Sprintf("model '%s' not found", req.Model))
		return
	case modelCloud:
		cloudUnauthorized(w, r)
		return
	}

	pause(r.Context(), vary(14*time.Millisecond, 0.3))

	if len(req.Messages) == 0 && req.KeepAlive != nil && req.KeepAlive.Duration == 0 {
		expireModel()
		writeJSON(w, http.StatusOK, ChatResponse{Model: req.Model, CreatedAt: time.Now().UTC(), Message: api.Message{Role: "assistant"}, Done: true, DoneReason: "unload"})
		return
	}

	if err := api.ValidateLegacyThinking(req.Think); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}

	if req.Think.Bool() {
		jsonError(w, http.StatusBadRequest, fmt.Sprintf("%q does not support thinking", req.Model))
		return
	}

	if err := checkOptions(req.Options); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if len(req.Messages) > 0 && len(req.Tools) > 0 {
		notBuiltYet(w, r)
		return
	}

	if !useModel(r.Context(), req.KeepAlive) {
		return
	}
	defer releaseModel()
	loaded := time.Now()

	if len(req.Messages) == 0 {
		writeJSON(w, http.StatusOK, ChatResponse{Model: req.Model, CreatedAt: time.Now().UTC(), Message: api.Message{Role: "assistant"}, Done: true, DoneReason: "load"})
		return
	}

	prompt, err := renderChat(req.Messages)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	seed := req.Messages[len(req.Messages)-1].Content
	runModel(w, r, job{model: req.Model, prompt: prompt, seed: seed, format: req.Format, options: req.Options, stream: req.Stream == nil || *req.Stream, chat: true}, start, loaded)
}

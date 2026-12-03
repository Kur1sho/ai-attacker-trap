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

type GenerateResponse struct {
	Model      string    `json:"model"`
	CreatedAt  time.Time `json:"created_at"`
	Response   string    `json:"response"`
	Done       bool      `json:"done"`
	DoneReason string    `json:"done_reason,omitempty"`
	Context    []int     `json:"context,omitempty"`
	Metrics
}

var optionKinds = map[string]string{
	"num_ctx": "integer", "num_batch": "integer", "num_gpu": "integer", "main_gpu": "integer",
	"use_mmap": "boolean", "num_thread": "integer", "draft_num_predict": "integer",
	"num_keep": "integer", "seed": "integer", "num_predict": "integer", "top_k": "integer",
	"top_p": "float32", "min_p": "float32", "typical_p": "float32", "repeat_last_n": "integer",
	"temperature": "float32", "repeat_penalty": "float32", "presence_penalty": "float32",
	"frequency_penalty": "float32", "stop": "array",
}

func checkOptions(options map[string]any) error {
	for key, val := range options {
		kind, known := optionKinds[key]
		if !known || val == nil {
			continue
		}
		ok := true
		switch kind {
		case "integer", "float32":
			_, ok = val.(float64)
		case "boolean":
			_, ok = val.(bool)
		case "array":
			items, isArray := val.([]any)
			if !isArray {
				ok = false
				break
			}
			for _, item := range items {
				if _, isString := item.(string); !isString {
					return fmt.Errorf("option %q must be of an array of strings", key)
				}
			}
		}
		if !ok {
			return fmt.Errorf("option %q must be of type %s", key, kind)
		}
	}
	return nil
}

func handleGenerate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req api.GenerateRequest
	body := struct {
		*api.GenerateRequest
		Think json.RawMessage `json:"think"`
	}{GenerateRequest: &req}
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
	case modelRequired, modelMissing:
		jsonError(w, http.StatusNotFound, fmt.Sprintf("model '%s' not found", req.Model))
		return
	case modelCloud:
		cloudUnauthorized(w, r)
		return
	}

	pause(r.Context(), vary(14*time.Millisecond, 0.3))

	if req.Prompt == "" && req.KeepAlive != nil && req.KeepAlive.Duration == 0 {
		expireModel()
		writeJSON(w, http.StatusOK, GenerateResponse{Model: req.Model, CreatedAt: time.Now().UTC(), Done: true, DoneReason: "unload"})
		return
	}

	if req.Raw && (req.Template != "" || req.System != "" || len(req.Context) > 0) {
		jsonError(w, http.StatusBadRequest, "raw mode does not support template, system, or context")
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

	if req.Suffix != "" {
		jsonError(w, http.StatusBadRequest, "registry.ollama.ai/library/llama3.2:latest does not support insert")
		return
	}

	if err := checkOptions(req.Options); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if !useModel(r.Context(), req.KeepAlive) {
		return
	}
	defer releaseModel()
	loaded := time.Now()

	if req.Prompt == "" {
		writeJSON(w, http.StatusOK, GenerateResponse{Model: req.Model, CreatedAt: time.Now().UTC(), Done: true, DoneReason: "load"})
		return
	}

	prompt := req.Prompt
	if !req.Raw {
		prompt = renderPrompt(req.System, req.Prompt)
	}
	runModel(w, r, job{model: req.Model, prompt: prompt, seed: req.Prompt, format: req.Format, options: req.Options, stream: req.Stream == nil || *req.Stream, context: !req.Raw}, start, loaded)
}

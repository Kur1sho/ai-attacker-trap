package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"time"

	"github.com/Kur1sho/ai-attacker-trap/decoy/api"
)

type GenerateRequest struct {
	Model           string          `json:"model"`
	Runner          string          `json:"runner,omitempty"`
	Prompt          string          `json:"prompt"`
	Suffix          string          `json:"suffix"`
	System          string          `json:"system"`
	Template        string          `json:"template"`
	Context         []int           `json:"context,omitempty"`
	Stream          *bool           `json:"stream,omitempty"`
	Raw             bool            `json:"raw,omitempty"`
	Format          json.RawMessage `json:"format,omitempty"`
	KeepAlive       *Duration       `json:"keep_alive,omitempty"`
	Images          []api.ImageData `json:"images,omitempty"`
	Options         map[string]any  `json:"options"`
	Think           *ThinkValue     `json:"think,omitempty"`
	Truncate        *bool           `json:"truncate,omitempty"`
	Shift           *bool           `json:"shift,omitempty"`
	DebugRenderOnly bool            `json:"_debug_render_only,omitempty"`
	Logprobs        bool            `json:"logprobs,omitempty"`
	TopLogprobs     int             `json:"top_logprobs,omitempty"`
}

type GenerateResponse struct {
	Model      string    `json:"model"`
	CreatedAt  time.Time `json:"created_at"`
	Response   string    `json:"response"`
	Done       bool      `json:"done"`
	DoneReason string    `json:"done_reason,omitempty"`
	Context    []int     `json:"context,omitempty"`
	Metrics
}

type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	d.Duration = 5 * time.Minute
	switch t := v.(type) {
	case float64:
		if t < 0 {
			d.Duration = time.Duration(math.MaxInt64)
		} else {
			d.Duration = time.Duration(t * float64(time.Second))
		}
	case string:
		var err error
		d.Duration, err = time.ParseDuration(t)
		if err != nil {
			return err
		}
		if d.Duration < 0 {
			d.Duration = time.Duration(math.MaxInt64)
		}
	default:
		return fmt.Errorf("Unsupported type: '%s'", reflect.TypeOf(v))
	}
	return nil
}

type ThinkValue struct {
	Value any
}

func (t *ThinkValue) UnmarshalJSON(data []byte) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	switch value.(type) {
	case nil, bool, string:
		t.Value = value
		return nil
	default:
		return fmt.Errorf("think must be a boolean or string")
	}
}

func (t *ThinkValue) value() any {
	if t == nil {
		return nil
	}
	return t.Value
}

func (t *ThinkValue) on() bool {
	switch v := t.value().(type) {
	case bool:
		return v
	case string:
		return true
	}
	return false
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
	var req GenerateRequest
	body := struct {
		*GenerateRequest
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

	if level, isString := req.Think.value().(string); isString {
		switch level {
		case "low", "medium", "high", "max":
		default:
			jsonError(w, http.StatusBadRequest, fmt.Sprintf("invalid think value: %q (must be \"high\", \"medium\", \"low\", \"max\", true, or false)", level))
			return
		}
	}

	if req.Think.on() {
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

	runModel(w, r, req, start, loaded)
}

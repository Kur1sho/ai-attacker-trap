package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

//go:embed responses/show-llama3.2.json
var showLlama []byte

type ShowRequest struct {
	Model string `json:"model"`
	Name  string `json:"name"`
}

type v1Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

func handleShow(w http.ResponseWriter, r *http.Request) {
	var req ShowRequest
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

	kind, detail := findModel(name)
	switch kind {
	case modelFound:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(showLlama)
	case modelRequired:
		jsonError(w, http.StatusBadRequest, "model is required")
	case modelConflict:
		jsonError(w, http.StatusBadRequest, detail)
	case modelInvalid:
		jsonError(w, http.StatusBadRequest, "invalid model name")
	case modelMissing:
		jsonError(w, http.StatusNotFound, fmt.Sprintf("model '%s' not found", detail))
	default:
		notBuiltYet(w, r)
	}
}

func handleV1Model(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("model")
	kind, detail := findModel(name)
	switch kind {
	case modelFound:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v1Model{ID: name, Object: "model", Created: 1796234000, OwnedBy: "library"})
	case modelRequired:
		v1Error(w, http.StatusBadRequest, "invalid_request_error", "model is required")
	case modelConflict:
		v1Error(w, http.StatusBadRequest, "invalid_request_error", detail)
	case modelInvalid:
		v1Error(w, http.StatusBadRequest, "invalid_request_error", "invalid model name")
	case modelMissing:
		v1Error(w, http.StatusNotFound, "not_found_error", fmt.Sprintf("model '%s' not found", detail))
	default:
		notBuiltYet(w, r)
	}
}

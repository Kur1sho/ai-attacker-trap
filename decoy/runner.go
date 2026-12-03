package main

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Kur1sho/ai-attacker-trap/decoy/api"
	"github.com/Kur1sho/ai-attacker-trap/decoy/tokenizer"
)

var cannedReplies = []string{
	"How can I assist you today?",
	"I'm not sure I understand what you're asking. Could you please provide more context or clarify your question?",
	"I can't help with that. Is there anything else I can help you with?",
	"I'd be happy to help! However, I need a bit more information. Could you please provide more details about what you're looking for?",
}

var slot = make(chan struct{}, 1)

type Metrics struct {
	TotalDuration         time.Duration `json:"total_duration,omitempty"`
	LoadDuration          time.Duration `json:"load_duration,omitempty"`
	PromptEvalCount       int           `json:"prompt_eval_count,omitempty"`
	PromptEvalCachedCount *int          `json:"prompt_eval_cached_count,omitempty"`
	PromptEvalDuration    time.Duration `json:"prompt_eval_duration,omitempty"`
	EvalCount             int           `json:"eval_count,omitempty"`
	EvalDuration          time.Duration `json:"eval_duration,omitempty"`
}

type job struct {
	model   string
	prompt  string
	seed    string
	format  json.RawMessage
	options map[string]any
	stream  bool
	chat    bool
	context bool
}

type sender struct {
	w      http.ResponseWriter
	stream bool
	chat   bool
	text   strings.Builder
}

func (s *sender) send(res GenerateResponse) {
	if !s.stream {
		s.text.WriteString(res.Response)
		if !res.Done {
			return
		}
		res.Response = s.text.String()
	}
	var out any = res
	if s.chat {
		out = ChatResponse{Model: res.Model, CreatedAt: res.CreatedAt, Message: api.Message{Role: "assistant", Content: res.Response}, Done: res.Done, DoneReason: res.DoneReason, Metrics: res.Metrics}
	}
	if !s.stream {
		writeJSON(s.w, http.StatusOK, out)
		return
	}
	body, _ := json.Marshal(out)
	s.w.Header().Set("Content-Type", "application/x-ndjson")
	s.w.Write(append(body, '\n'))
	s.w.(http.Flusher).Flush()
}

func (s *sender) fail(message string) {
	if !s.stream {
		jsonError(s.w, http.StatusInternalServerError, message)
		return
	}
	body, _ := json.Marshal(map[string]string{"error": message})
	s.w.Header().Set("Content-Type", "application/json")
	s.w.WriteHeader(http.StatusInternalServerError)
	s.w.Write(body)
	s.w.(http.Flusher).Flush()
}

func runModel(w http.ResponseWriter, r *http.Request, j job, start, loaded time.Time) {
	ctx := r.Context()
	out := &sender{w: w, stream: j.stream, chat: j.chat}

	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-slot }()

	if err := checkFormat(j.format); err != nil {
		out.fail(err.Error())
		return
	}

	tokens := append([]int{tokenizer.BOS}, tokenizer.Encode(j.prompt)...)
	cached := reuse(tokens)
	slotTokens = tokens

	evalStart := time.Now()
	if !pause(ctx, readTime(len(tokens)-cached)) {
		return
	}
	promptTime := time.Since(evalStart)

	reply := tokenizer.Encode(pickReply(j.seed))
	doneReason, evalCount := "stop", len(reply)+1
	if n := numPredict(j.options); n > 0 && n <= len(reply) {
		reply, doneReason, evalCount = reply[:n], "length", n
	}

	genStart := time.Now()
	genEnd := genStart
	var text strings.Builder
	for i, id := range reply {
		if i > 0 && !pause(ctx, vary(85*time.Millisecond, 0.12)) {
			return
		}
		genEnd = time.Now()
		text.WriteString(tokenizer.Piece(id))
		out.send(GenerateResponse{Model: j.model, CreatedAt: time.Now().UTC(), Response: tokenizer.Piece(id)})
	}
	if doneReason == "stop" {
		if !pause(ctx, vary(85*time.Millisecond, 0.12)) {
			return
		}
		genEnd = time.Now()
	}
	genTime := max(genEnd.Sub(genStart), time.Microsecond)
	slotTokens = append(slices.Clip(tokens), reply[:evalCount-1]...)

	final := GenerateResponse{Model: j.model, CreatedAt: time.Now().UTC(), Done: true, DoneReason: doneReason}
	final.TotalDuration = time.Since(start)
	final.LoadDuration = loaded.Sub(start)
	if j.context {
		final.Context = tokenizer.Encode(j.prompt + text.String())
	}
	final.PromptEvalCount = len(tokens)
	final.PromptEvalCachedCount = &cached
	final.PromptEvalDuration = asMillis(promptTime)
	final.EvalCount = evalCount
	final.EvalDuration = asMillis(genTime)
	out.send(final)
}

func renderPrompt(system, prompt string) string {
	return "<|start_header_id|>system<|end_header_id|>\n\nCutting Knowledge Date: December 2023\n\n" + system +
		"<|eot_id|><|start_header_id|>user<|end_header_id|>\n\n" + prompt +
		"<|eot_id|><|start_header_id|>assistant<|end_header_id|>\n\n"
}

func checkFormat(format json.RawMessage) error {
	switch string(format) {
	case "", "null", `""`, `"json"`:
		return nil
	}
	if format[0] == '{' {
		return nil
	}
	return fmt.Errorf("invalid format: %q; expected \"json\" or a valid JSON Schema object", []byte(format))
}

func pickReply(prompt string) string {
	h := fnv.New32a()
	h.Write([]byte(prompt))
	return cannedReplies[h.Sum32()%uint32(len(cannedReplies))]
}

func numPredict(options map[string]any) int {
	if n, ok := options["num_predict"].(float64); ok {
		return int(int64(n))
	}
	return 0
}

func readTime(n int) time.Duration {
	if n == 1 {
		return vary(110*time.Millisecond, 0.15)
	}
	n = min(n, 4096)
	return vary(250*time.Millisecond+time.Duration(n)*27*time.Millisecond+time.Duration(n*n)*2*time.Microsecond, 0.1)
}

func vary(d time.Duration, spread float64) time.Duration {
	return time.Duration(float64(d) * (1 - spread + 2*spread*rand.Float64()))
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func asMillis(d time.Duration) time.Duration {
	ms := float64(d.Microseconds()) / 1e3
	return time.Duration(ms * float64(time.Millisecond))
}

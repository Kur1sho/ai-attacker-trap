package main

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Kur1sho/ai-attacker-trap/decoy/api"
)

var state struct {
	sync.Mutex
	ready     bool
	loading   chan struct{}
	keepAlive time.Duration
	expiresAt time.Time
	users     int
	timer     *time.Timer
}

func useModel(ctx context.Context, keepAlive *api.Duration) bool {
	state.Lock()
	for !state.ready {
		if state.loading == nil {
			state.loading = make(chan struct{})
			state.keepAlive = 5 * time.Minute
			if keepAlive != nil {
				state.keepAlive = keepAlive.Duration
			}
			go finishLoading(ctx, state.loading)
		}
		wait := state.loading
		state.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return false
		}
		state.Lock()
	}
	state.users++
	stopTimer()
	if keepAlive != nil {
		state.keepAlive = keepAlive.Duration
	}
	state.Unlock()
	return true
}

func finishLoading(ctx context.Context, done chan struct{}) {
	ok := pause(ctx, vary(7600*time.Millisecond, 0.12))
	state.Lock()
	state.ready = ok
	state.loading = nil
	state.Unlock()
	close(done)
}

func releaseModel() {
	state.Lock()
	defer state.Unlock()
	state.users--
	if state.users > 0 {
		return
	}
	if state.keepAlive <= 0 {
		unloadModel()
		return
	}
	state.expiresAt = time.Now().Add(state.keepAlive)
	var t *time.Timer
	t = time.AfterFunc(state.keepAlive, func() {
		state.Lock()
		defer state.Unlock()
		if state.timer == t {
			unloadModel()
		}
	})
	state.timer = t
}

func expireModel() {
	state.Lock()
	defer state.Unlock()
	if !state.ready && state.loading == nil {
		return
	}
	stopTimer()
	state.expiresAt = time.Now()
	state.keepAlive = 0
	if state.ready && state.users == 0 {
		unloadModel()
	}
}

func unloadModel() {
	stopTimer()
	state.ready = false
	state.expiresAt = time.Time{}
	slotTokens, saved = nil, nil
}

func stopTimer() {
	if state.timer != nil {
		state.timer.Stop()
		state.timer = nil
	}
}

func handlePs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	state.Lock()
	up := state.ready || state.loading != nil
	expires := state.expiresAt
	if expires.IsZero() {
		expires = time.Now().Add(state.keepAlive)
	}
	state.Unlock()
	if !up {
		fmt.Fprint(w, `{"models":[]}`)
		return
	}
	at, _ := expires.MarshalJSON()
	fmt.Fprintf(w, `{"models":[{"name":"llama3.2:latest","model":"llama3.2:latest","size":2567826307,"digest":"a80c4f17acd55265feec403c7aef86be0c25983ab279d83f3bcd3abbcb5b8b72","details":{"parent_model":"","format":"gguf","family":"llama","families":["llama"],"parameter_size":"3.2B","quantization_level":"Q4_K_M"},"expires_at":%s,"size_vram":0,"context_length":4096,"runner":"llamacpp"}]}`, at)
}

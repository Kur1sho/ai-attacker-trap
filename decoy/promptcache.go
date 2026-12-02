package main

import "slices"

const savedLimit = 74898

var (
	slotTokens []int
	saved      [][]int
)

func reuse(tokens []int) int {
	update := true
	if len(slotTokens) > 0 {
		sim := float32(sharedPrefix(slotTokens, tokens)) / float32(len(tokens))
		if sim > 0.1 {
			update = sim*float32(len(tokens))/float32(len(slotTokens)) < 0.5
		}
	}
	if update || betterSaved(tokens) >= 0 {
		savePrompt(slotTokens)
		if i := betterSaved(tokens); i >= 0 {
			slotTokens = saved[i]
			saved = slices.Delete(saved, i, i+1)
		}
	}
	return min(sharedPrefix(slotTokens, tokens), len(tokens)-1)
}

func betterSaved(tokens []int) int {
	n := sharedPrefix(slotTokens, tokens)
	keepBest, simBest := float32(-1), float32(n)/float32(len(tokens))
	if len(slotTokens) > 0 {
		keepBest = float32(n) / float32(len(slotTokens))
	}
	best := -1
	for i, s := range saved {
		n := sharedPrefix(s, tokens)
		keep, sim := float32(n)/float32(len(s)), float32(n)/float32(len(tokens))
		if keep >= 0.25 && keepBest < keep && simBest < sim {
			keepBest, simBest, best = keep, sim, i
		}
	}
	return best
}

func savePrompt(p []int) {
	if len(p) == 0 {
		return
	}
	for _, s := range saved {
		if sharedPrefix(s, p) == len(p) {
			return
		}
	}
	saved = slices.DeleteFunc(saved, func(s []int) bool {
		return sharedPrefix(s, p) == len(s)
	})
	for len(saved) > 0 && savedTokens()+len(p) > savedLimit {
		saved = saved[1:]
	}
	saved = append(saved, p)
}

func savedTokens() int {
	n := 0
	for _, s := range saved {
		n += len(s)
	}
	return n
}

func sharedPrefix(a, b []int) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

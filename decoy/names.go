package main

import (
	"fmt"
	"strings"
)

var llama = modelName{Host: "registry.ollama.ai", Namespace: "library", Model: "llama3.2", Tag: "latest"}

const (
	modelFound = iota
	modelRequired
	modelConflict
	modelInvalid
	modelMissing
	modelCloud
)

func findModel(raw string) (int, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return modelRequired, ""
	}

	base, source := splitSource(raw)
	if source != "" {
		if _, nested := splitSource(base); nested != "" {
			return modelConflict, fmt.Sprintf("use either :local or :cloud, not both: %q", raw)
		}
	}
	if source == "cloud" {
		return modelCloud, ""
	}

	n := parseName(base)
	if !n.valid() {
		return modelInvalid, ""
	}
	if n.sameAs(llama) {
		return modelFound, ""
	}
	return modelMissing, n.existing().short()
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
	Scheme    string
}

func parseName(s string) modelName {
	n := modelName{Host: "registry.ollama.ai", Namespace: "library", Tag: "latest", Scheme: "https"}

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

	if scheme, host, hasScheme := strings.Cut(s, "://"); hasScheme {
		if scheme != "" {
			n.Scheme = scheme
		}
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

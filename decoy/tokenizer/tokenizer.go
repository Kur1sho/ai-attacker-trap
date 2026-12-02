package tokenizer

import (
	"container/heap"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

//go:embed encoder.json
var encoderJSON []byte

//go:embed vocab.bpe
var vocabBPE []byte

const BOS = 128000

var (
	vocab    map[string]int
	ranks    = map[string]int{}
	special  = map[string]int{}
	pieces   = make([]string, 128256)
	byteRune [256]rune
)

func init() {
	next := rune(256)
	for b := range 256 {
		if b >= '!' && b <= '~' || b >= 0xA1 && b <= 0xAC || b >= 0xAE {
			byteRune[b] = rune(b)
		} else {
			byteRune[b] = next
			next++
		}
	}
	runeByte := map[rune]byte{}
	for b, r := range byteRune {
		runeByte[r] = byte(b)
	}

	if err := json.Unmarshal(encoderJSON, &vocab); err != nil {
		panic(err)
	}
	for text, id := range vocab {
		var piece []byte
		for _, r := range text {
			piece = append(piece, runeByte[r])
		}
		pieces[id] = string(piece)
	}

	for i, line := range strings.Split(string(vocabBPE), "\n") {
		parts := strings.Fields(line)
		if len(parts) == 2 {
			ranks[parts[0]+" "+parts[1]] = i
		}
	}

	names := []string{"begin_of_text", "end_of_text", "reserved_special_token_0", "reserved_special_token_1", "finetune_right_pad_id", "reserved_special_token_2", "start_header_id", "end_header_id", "eom_id", "eot_id", "python_tag"}
	for id := 128000; id < 128256; id++ {
		name := fmt.Sprintf("reserved_special_token_%d", id-128008)
		if id-128000 < len(names) {
			name = names[id-128000]
		}
		special["<|"+name+"|>"] = id
		pieces[id] = "<|" + name + "|>"
	}
}

func Encode(text string) []int {
	var ids []int
	for {
		start, end, id := findSpecial(text)
		ids = encodeText(text[:start], ids)
		if end == 0 {
			return ids
		}
		ids = append(ids, id)
		text = text[end:]
	}
}

func Piece(id int) string {
	if id < 0 || id >= len(pieces) {
		return ""
	}
	return pieces[id]
}

func findSpecial(text string) (int, int, int) {
	for i := 0; ; i++ {
		j := strings.Index(text[i:], "<|")
		if j < 0 {
			return len(text), 0, 0
		}
		i += j
		k := strings.Index(text[i+2:], "|>")
		if k < 0 {
			return len(text), 0, 0
		}
		end := i + 2 + k + 2
		if id, ok := special[text[i:end]]; ok {
			return i, end, id
		}
	}
}

func encodeText(text string, ids []int) []int {
	for _, word := range split(text) {
		var b strings.Builder
		for i := 0; i < len(word); i++ {
			b.WriteRune(byteRune[word[i]])
		}
		encoded := b.String()
		if id, ok := vocab[encoded]; ok {
			ids = append(ids, id)
			continue
		}
		ids = merge(encoded, ids)
	}
	return ids
}

func split(text string) []string {
	c := []rune(text)
	n := len(c)
	is := func(i int, f func(rune) bool) bool {
		return i < n && f(c[i])
	}
	newline := func(r rune) bool {
		return r == '\r' || r == '\n'
	}
	other := func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}

	var words []string
	start := 0
	add := func(end int) {
		if end > start {
			words = append(words, string(c[start:end]))
		}
		start = end
	}

	for pos := 0; pos < n; {
		r := c[pos]

		if r == '\'' && pos+1 < n {
			a := unicode.ToLower(c[pos+1])
			if a == 's' || a == 't' || a == 'm' || a == 'd' {
				pos += 2
				add(pos)
				continue
			}
			if pos+2 < n {
				b := unicode.ToLower(c[pos+2])
				if a == 'r' && b == 'e' || a == 'v' && b == 'e' || a == 'l' && b == 'l' {
					pos += 3
					add(pos)
					continue
				}
			}
		}

		if !newline(r) && !unicode.IsNumber(r) && (unicode.IsLetter(r) || is(pos+1, unicode.IsLetter)) {
			pos++
			for is(pos, unicode.IsLetter) {
				pos++
			}
			add(pos)
			continue
		}

		if unicode.IsNumber(r) {
			first := pos
			for is(pos, unicode.IsNumber) {
				pos++
				if pos-first == 3 {
					add(pos)
					first = pos
				}
			}
			add(pos)
			continue
		}

		p := pos
		if r == ' ' {
			p++
		}
		if is(p, other) {
			pos = p
			for is(pos, other) {
				pos++
			}
			for is(pos, newline) {
				pos++
			}
			add(pos)
			continue
		}

		spaces, lastNewline := 0, 0
		for is(pos+spaces, unicode.IsSpace) {
			if newline(c[pos+spaces]) {
				lastNewline = pos + spaces + 1
			}
			spaces++
		}
		switch {
		case lastNewline > 0:
			pos = lastNewline
		case spaces > 1 && pos+spaces < n:
			pos += spaces - 1
		case spaces > 0:
			pos += spaces
		default:
			pos++
		}
		add(pos)
	}
	return words
}

type pair struct {
	left, right, rank int
	text              string
}

type queue []pair

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	return q[i].rank < q[j].rank || q[i].rank == q[j].rank && q[i].left < q[j].left
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)   { *q = append(*q, x.(pair)) }
func (q *queue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

func merge(word string, ids []int) []int {
	type symbol struct {
		text       string
		prev, next int
	}
	var syms []symbol
	for _, r := range word {
		syms = append(syms, symbol{text: string(r), prev: len(syms) - 1, next: len(syms) + 1})
	}

	q := &queue{}
	try := func(left, right int) {
		if left < 0 || right >= len(syms) {
			return
		}
		if rank, ok := ranks[syms[left].text+" "+syms[right].text]; ok {
			heap.Push(q, pair{left, right, rank, syms[left].text + syms[right].text})
		}
	}
	for i := 0; i+1 < len(syms); i++ {
		try(i, i+1)
	}

	for q.Len() > 0 {
		p := heap.Pop(q).(pair)
		left, right := &syms[p.left], &syms[p.right]
		if left.text == "" || right.text == "" || left.next != p.right || left.text+right.text != p.text {
			continue
		}
		left.text = p.text
		right.text = ""
		left.next = right.next
		if right.next < len(syms) {
			syms[right.next].prev = p.left
		}
		try(left.prev, p.left)
		try(p.left, left.next)
	}

	for _, s := range syms {
		if s.text == "" {
			continue
		}
		if id, ok := vocab[s.text]; ok {
			ids = append(ids, id)
			continue
		}
		for _, r := range s.text {
			ids = append(ids, vocab[string(r)])
		}
	}
	return ids
}

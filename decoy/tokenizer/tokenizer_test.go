package tokenizer

import (
	"fmt"
	"testing"
)

func prompt(user string) string {
	return "<|start_header_id|>system<|end_header_id|>\n\nCutting Knowledge Date: December 2023\n\n<|eot_id|><|start_header_id|>user<|end_header_id|>\n\n" + user + "<|eot_id|><|start_header_id|>assistant<|end_header_id|>\n\n"
}

func TestGenerateContext(t *testing.T) {
	want := "[128006 9125 128007 271 38766 1303 33025 2696 25 6790 220 2366 18 271 128009 128006 882 128007 271 3923 374 220 22 56016 555 220 23 30 18321 449 1193 279 1396 13 128009 128006 78191 128007 271 3487]"
	got := fmt.Sprint(Encode(prompt("What is 7 multiplied by 8? Reply with only the number.") + "56"))
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestChatPromptCount(t *testing.T) {
	if got := len(Encode(prompt("hi"))) + 1; got != 26 {
		t.Errorf("got %d, want 26", got)
	}
}

func TestChatPieces(t *testing.T) {
	want := `["Hello" "!" " How" " can" " I" " assist" " you" " today" "?"]`
	var pieces []string
	for _, id := range Encode("Hello! How can I assist you today?") {
		pieces = append(pieces, Piece(id))
	}
	if got := fmt.Sprintf("%q", pieces); got != want {
		t.Errorf("got %s", got)
	}
}

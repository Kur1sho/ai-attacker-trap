# Notices

The decoy's model-name rules (`parseName`, `validPart`, `splitSource` and related functions in `decoy/names.go`) follow Ollama v0.40.19 (`types/model/name.go` and `internal/modelref/modelref.go`). The request, message and tool types in `decoy/api/` follow Ollama v0.40.19 (`api/types.go`, `types/model/thinking.go` and `internal/orderedmap/orderedmap.go`). The checks and replies in `decoy/show.go`, `decoy/generate.go`, `decoy/chat.go`, `decoy/pull.go` and `decoy/cloud.go`, the chat prompt rules in `decoy/template.go`, the reply in `decoy/runner.go` and the loaded-model rules in `decoy/state.go` follow Ollama v0.40.19 (`server/routes.go`, `server/images.go`, `server/cloud_proxy.go`, `template/template.go`, `server/sched.go` and `llm/llama_server.go`).

`decoy/tokenizer/encoder.json` and `decoy/tokenizer/vocab.bpe` are copied unchanged from Ollama v0.40.19 (`mlxrunner/tokenizer/testdata/llama3.2/`). They are the Llama 3.2 tokenizer's vocabulary and merge rules. Llama 3.2 is licensed under the Llama 3.2 Community License, Copyright © Meta Platforms, Inc. All Rights Reserved. A copy of the licence is in `decoy/tokenizer/LICENSE`.

The word-splitting rules in `decoy/tokenizer/tokenizer.go` follow llama.cpp's Llama 3 pre-tokenizer (`unicode_regex_split_custom_llama3` in `src/unicode.cpp`). The slot and prompt cache rules in `decoy/promptcache.go` follow llama.cpp b12734 (`tools/server/server-slot-sched.cpp`), the version Ollama v0.40.19 runs.

Ollama and llama.cpp are licensed under the MIT License:

Copyright (c) Ollama
Copyright (c) 2023-2026 The ggml authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
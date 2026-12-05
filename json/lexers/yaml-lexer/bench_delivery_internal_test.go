// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer

import (
	"compress/gzip"
	"io"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-openapi/go-yaml/codec"
	"github.com/go-openapi/go-yaml/parser"
)

// BenchmarkYLDelivery compares four ways to hand over the same tokens:
//
//   - materialized: YL as it stands, which builds l.toks and replays it, with one
//     lexer reset by ResetWithBytes, so l.toks keeps its capacity across loops;
//   - materialized-fresh: the same with a new lexer per loop, as a one-shot caller
//     pays it;
//   - pull: iter.Pull over codec.JSONTokens, as a streaming NextToken would;
//   - range: a range over codec.JSONTokens, as a streaming Tokens would.
//
// Both streaming variants map each token as appendToken does, without appending
// it. Their gap to materialized is the l.toks slice, plus the coroutine switch
// of iter.Pull for pull.
func BenchmarkYLDelivery(b *testing.B) {
	for name, data := range blockCorpus(b) {
		b.Run(name+"/materialized", func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			l := NewWithBytes(nil)
			for b.Loop() {
				l.ResetWithBytes(data)
				for tok := l.NextToken(); !tok.IsEOF(); tok = l.NextToken() {
					if !l.Ok() {
						b.Fatal(l.Err())
					}
				}
			}
		})

		b.Run(name+"/materialized-fresh", func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				l := NewWithBytes(data)
				for tok := l.NextToken(); !tok.IsEOF(); tok = l.NextToken() {
					if !l.Ok() {
						b.Fatal(l.Err())
					}
				}
			}
		})

		b.Run(name+"/pull", func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				ts := codec.ToJSONTokens(data, parser.WithMergeKeys()).OneDocument()
				next, stop := iter.Pull(ts.Tokens())
				for {
					tk, ok := next()
					if !ok {
						break
					}
					sinkEmit = streamed(tk, ts.Depth())
				}
				stop()
				if err := ts.Err(); err != nil {
					b.Fatal(err)
				}
			}
		})

		b.Run(name+"/range", func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				ts := codec.ToJSONTokens(data, parser.WithMergeKeys()).OneDocument()
				for tk := range ts.Tokens() {
					sinkEmit = streamed(tk, ts.Depth())
				}
				if err := ts.Err(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

var sinkEmit emit //nolint:gochecknoglobals // keeps the compiler from dropping the work

// streamed does the per-token work of appendToken, without the append.
func streamed(tk codec.JSONToken, depth int) emit {
	value := jsonValue(tk)

	return emit{
		tok:  jsonToken(tk, value),
		lvl:  depth,
		off:  uint64(max(tk.At.Offset(), 0)),
		line: int(tk.At.Line),
		col:  int(tk.At.Column),
	}
}

// blockCorpus reads testdata/workloads/*.yaml.gz, the corpus written as block-style YAML.
func blockCorpus(b *testing.B) map[string][]byte {
	b.Helper()

	entries, err := filepath.Glob(filepath.Join("testdata", "workloads", "*.yaml.gz"))
	if err != nil {
		b.Fatal(err)
	}

	out := make(map[string][]byte, len(entries))
	for _, path := range entries {
		name := strings.TrimSuffix(filepath.Base(path), ".yaml.gz")
		if name == "citm_catalog_min" {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			b.Fatal(err)
		}
		zr, err := gzip.NewReader(f)
		if err != nil {
			b.Fatal(err)
		}
		data, err := io.ReadAll(zr)
		if err != nil {
			b.Fatal(err)
		}
		_ = zr.Close()
		_ = f.Close()
		out[name] = data
	}

	return out
}

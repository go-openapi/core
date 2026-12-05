// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer_test

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	yamllexer "github.com/go-openapi/core/json/lexers/yaml-lexer"
	"github.com/go-openapi/core/json/testdata/workloads"
)

// BenchmarkYLCorpus lexes each corpus workload through YL.
//
// The documents are the JSON corpus the default-lexer benchmarks use, read as
// YAML: JSON is a subset, so both engines see identical bytes and the figure
// compares the engines rather than the input. b.SetBytes is the input size, so
// the MB/s reported is input throughput and sits beside the numbers in
// benchmarks/lexers/lanes/benchviz/benchmark.txt.
func BenchmarkYLCorpus(b *testing.B) {
	suite, err := workloads.Corpus()
	if err != nil {
		b.Fatal(err)
	}

	for _, wl := range suite {
		b.Run(wl.Name+"/pull", func(b *testing.B) {
			b.SetBytes(int64(len(wl.Data)))
			b.ReportAllocs()
			for b.Loop() {
				l := yamllexer.NewWithBytes(wl.Data)
				for tok := l.NextToken(); !tok.IsEOF(); tok = l.NextToken() {
					if !l.Ok() {
						b.Fatal(l.Err())
					}
				}
			}
		})

		b.Run(wl.Name+"/push", func(b *testing.B) {
			b.SetBytes(int64(len(wl.Data)))
			b.ReportAllocs()
			for b.Loop() {
				l := yamllexer.NewWithBytes(wl.Data)
				for range l.Tokens() { //nolint:revive // draining is the measurement
				}
				if !l.Ok() {
					b.Fatal(l.Err())
				}
			}
		})
	}
}

// blockWorkloads reads the corpus written as block-style YAML.
//
// The JSON corpus is entirely flow style, which is the shape a YAML reader
// finds hardest and not the shape the documents this lexer is pointed at take.
// These are the same values written the way an OpenAPI document is written,
// generated once with go-yaml's encoder and committed beside the JSON.
func blockWorkloads(b *testing.B) []workloads.Workload {
	b.Helper()

	entries, err := filepath.Glob(filepath.Join("testdata", "workloads", "*.yaml.gz"))
	if err != nil {
		b.Fatal(err)
	}

	out := make([]workloads.Workload, 0, len(entries))
	for _, path := range entries {
		name := strings.TrimSuffix(filepath.Base(path), ".yaml.gz")
		if name == "citm_catalog_min" {
			// Minifying JSON changes nothing once it is re-written as YAML, so
			// this holds the same bytes as citm_catalog and would report the
			// same measurement twice.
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
		zr.Close()
		f.Close()

		out = append(out, workloads.Workload{Name: name, Data: data})
	}

	return out
}

// BenchmarkYLBlock lexes the corpus written as block-style YAML, which is the
// shape the documents this lexer reads actually take.
func BenchmarkYLBlock(b *testing.B) {
	for _, wl := range blockWorkloads(b) {
		b.Run(wl.Name, func(b *testing.B) {
			b.SetBytes(int64(len(wl.Data)))
			b.ReportAllocs()
			for b.Loop() {
				l := yamllexer.NewWithBytes(wl.Data)
				for tok := l.NextToken(); !tok.IsEOF(); tok = l.NextToken() {
					if !l.Ok() {
						b.Fatal(l.Err())
					}
				}
			}
		})
	}
}

// BenchmarkYLPointer measures what tracking the JSON pointer costs, which the
// lexer computes itself from the token kinds while go-yaml computes the same
// pointer from its own frames as it converts.
func BenchmarkYLPointer(b *testing.B) {
	for _, wl := range blockWorkloads(b) {
		for _, tc := range []struct {
			name string
			opts []yamllexer.Option
		}{
			{"off", nil},
			{"on", []yamllexer.Option{yamllexer.WithJSONPointer(true)}},
		} {
			b.Run(wl.Name+"/"+tc.name, func(b *testing.B) {
				b.SetBytes(int64(len(wl.Data)))
				b.ReportAllocs()
				for b.Loop() {
					l := yamllexer.NewWithBytes(wl.Data, tc.opts...)
					for range l.Tokens() { //nolint:revive // draining is the measurement
					}
					if !l.Ok() {
						b.Fatal(l.Err())
					}
				}
			})
		}
	}
}

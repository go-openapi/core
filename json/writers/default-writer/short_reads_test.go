// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package writer

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-openapi/testify/v2/require"
)

// copyWriter holds the methods that read from an [io.Reader].
type copyWriter interface {
	StringCopy(r io.Reader)
	RawCopy(r io.Reader)
	NumberCopy(r io.Reader)
	Err() error
}

// stutteringReader returns no byte and no error before each read, which [io.Reader] allows.
type stutteringReader struct {
	r    io.Reader
	idle bool
}

func (s *stutteringReader) Read(p []byte) (int, error) {
	if s.idle = !s.idle; s.idle {
		return 0, nil
	}

	return s.r.Read(p)
}

// idleReader never returns anything.
type idleReader struct{}

func (idleReader) Read([]byte) (int, error) { return 0, nil }

type copyWriterCase struct {
	name string
	// open returns a writer to w, and a function that flushes it.
	open func(w io.Writer) (copyWriter, func() error)
}

func copyWriters() []copyWriterCase {
	var cases []copyWriterCase
	for name, policy := range map[string]UTF8Policy{
		"strict": UTF8Strict, "replace": UTF8Replace, "passthrough": UTF8Passthrough,
	} {
		cases = append(
			cases,
			copyWriterCase{
				name: "unbuffered, " + name,
				open: func(w io.Writer) (copyWriter, func() error) {
					return NewUnbuffered(
						w,
						WithUnbufferedUTF8Policy(policy),
					), func() error { return nil }
				},
			},
			copyWriterCase{
				name: "buffered, " + name,
				open: func(w io.Writer) (copyWriter, func() error) {
					jw := NewBuffered(w, WithUTF8Policy(policy))

					return jw, jw.Flush
				},
			},
		)
	}

	return append(cases,
		copyWriterCase{name: "indented", open: func(w io.Writer) (copyWriter, func() error) {
			jw := NewIndented(w)

			return jw, jw.Flush
		}},
		copyWriterCase{name: "YAML", open: func(w io.Writer) (copyWriter, func() error) {
			jw := NewYAML(w)

			return jw, jw.Flush
		}},
	)
}

func copyMethods() map[string]func(copyWriter, io.Reader) {
	return map[string]func(copyWriter, io.Reader){
		"StringCopy": copyWriter.StringCopy,
		"RawCopy":    copyWriter.RawCopy,
		"NumberCopy": copyWriter.NumberCopy,
	}
}

// TestCopyShortReads checks that the output does not depend on how the reader returns its bytes.
func TestCopyShortReads(t *testing.T) {
	const text = "a\"b\n h\u00e9llo \U0001F600 \u4e16\u754c "

	for _, tc := range copyWriters() {
		for method, call := range copyMethods() {
			t.Run(tc.name+", "+method, func(t *testing.T) {
				for _, in := range []string{"", "1", text, strings.Repeat(text, 1000)} {
					run := func(r io.Reader) string {
						var out bytes.Buffer
						jw, flush := tc.open(&out)
						call(jw, r)
						require.NoError(t, jw.Err())
						require.NoError(t, flush())

						return out.String()
					}

					want := run(strings.NewReader(in))
					for i, r := range []io.Reader{
						&stutteringReader{r: strings.NewReader(in)},
						&stutteringReader{r: iotest.OneByteReader(strings.NewReader(in))},
						iotest.DataErrReader(strings.NewReader(in)),
						iotest.DataErrReader(iotest.OneByteReader(strings.NewReader(in))),
					} {
						require.Equalf(t, want, run(r), "reader %d, input %.40q", i, in)
					}
				}
			})
		}
	}
}

// TestCopyWithoutProgress reads from a reader that stops returning anything, between two runes and inside one.
func TestCopyWithoutProgress(t *testing.T) {
	for _, tc := range copyWriters() {
		for method, call := range copyMethods() {
			for _, in := range []string{"", "ab", "ab\xe4"} {
				t.Run(fmt.Sprintf("%s, %s %q", tc.name, method, in), func(t *testing.T) {
					jw, _ := tc.open(io.Discard)
					call(jw, io.MultiReader(strings.NewReader(in), idleReader{}))
					require.ErrorIs(t, jw.Err(), io.ErrNoProgress)
				})
			}
		}
	}
}

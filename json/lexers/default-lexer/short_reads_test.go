// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package lexer

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-openapi/testify/v2/assert"
	"github.com/go-openapi/testify/v2/require"
)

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

// dataErrReader returns its data and err in one read, then nothing but io.EOF.
type dataErrReader struct {
	data string
	err  error
}

func (d *dataErrReader) Read(p []byte) (int, error) {
	n := copy(p, d.data)
	d.data = d.data[n:]
	if len(d.data) > 0 {
		return n, nil
	}
	err := d.err
	d.err = io.EOF

	return n, err
}

// shortReaders returns readers that follow the contract of [io.Reader] in its less common ways.
func shortReaders() map[string]func(string) io.Reader {
	return map[string]func(string) io.Reader{
		"data with EOF": func(s string) io.Reader { return iotest.DataErrReader(strings.NewReader(s)) },
		"data with EOF, one byte at a time": func(s string) io.Reader {
			return iotest.DataErrReader(iotest.OneByteReader(strings.NewReader(s)))
		},
		"empty reads": func(s string) io.Reader { return &stutteringReader{r: strings.NewReader(s)} },
		"empty reads, one byte at a time": func(s string) io.Reader {
			return &stutteringReader{r: iotest.OneByteReader(strings.NewReader(s))}
		},
	}
}

func shortReadInputs() []string {
	return append(streamFastInputs(),
		`{"k":"`+strings.Repeat("x", 4090)+`","abcdefgh":"ijklmnop"}`,
		`[`+strings.Repeat(`true,false,null,-12.5e3,`, 400)+`"\ud83d\ude00"]`,
		`["`+strings.Repeat("x", 30)+`\ud83d\ude00"]`,
	)
}

// TestShortReads checks that the tokens do not depend on how the reader returns its bytes.
func TestShortReads(t *testing.T) {
	// 0 keeps the default buffer
	for _, window := range []int{0, 1, 2, 7, 32, 33} {
		for name, open := range shortReaders() {
			t.Run(fmt.Sprintf("%s, window of %d", name, window), func(t *testing.T) {
				for _, in := range shortReadInputs() {
					lex := func(r io.Reader) *L {
						l := New(r)
						if window > 0 {
							l.in.Buffer = l.in.Buffer[:window:window]
						}

						return l
					}
					want, wantErr := collectPullValues(lex(strings.NewReader(in)))

					got, err := collectPullValues(lex(open(in)))
					pushed := lex(open(in))
					gotPushed := collectPushT(pushed.Tokens())
					if wantErr != nil {
						// The whole-buffer and the streaming scanners may reject the same text with different errors,
						// see TestStreamFastEquivalence.
						require.Errorf(t, err, "pull %.80q", in)
						require.Errorf(t, pushed.Err(), "push %.80q", in)

						continue
					}
					require.NoErrorf(t, err, "pull %.80q", in)
					require.Equalf(t, fmt.Sprint(want), fmt.Sprint(got), "pull %.80q", in)
					require.NoErrorf(t, pushed.Err(), "push %.80q", in)
					require.Equalf(t, fmt.Sprint(want), fmt.Sprint(gotPushed), "push %.80q", in)
				}
			})
		}
	}
}

// TestShortReadErrors checks that the error of a reader comes after the bytes returned with it.
func TestShortReadErrors(t *testing.T) {
	errBroken := errors.New("broken pipe")
	doc := `["` + strings.Repeat("x", 5000) + `",1,`

	l := New(&dataErrReader{data: doc, err: errBroken})
	tokens := 0
	for range l.Tokens() {
		tokens++
	}
	require.ErrorIs(t, l.Err(), errBroken)
	assert.Equal(t, 3, tokens, "the bracket, the string and the number before the error")

	// the error does not outlive its reader
	l.ResetWithReader(strings.NewReader(`[1]`))
	for range l.Tokens() {
	}
	require.NoError(t, l.Err())
}

func TestReaderWithoutProgress(t *testing.T) {
	l := New(io.MultiReader(strings.NewReader(`[1,`), idleReader{}))
	for range l.Tokens() {
	}
	require.ErrorIs(t, l.Err(), io.ErrNoProgress)
}

type idleReader struct{}

func (idleReader) Read([]byte) (int, error) { return 0, nil }

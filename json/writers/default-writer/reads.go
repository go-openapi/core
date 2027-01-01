// SPDX-FileCopyrightText: Copyright 2015-2025 go-swagger maintainers
// SPDX-License-Identifier: Apache-2.0

package writer

import "io"

// maxEmptyReads is the number of reads in a row that may return nothing, as in bufio.
const maxEmptyReads = 100

// readSome reads from r until it gets at least one byte or an error. It may return both, as r does.
//
// An [io.Reader] may return nothing and no error, which does not mean the end of the input.
// readSome gives up with [io.ErrNoProgress] when that goes on, as bufio does.
func readSome(r io.Reader, buf []byte) (int, error) {
	for range maxEmptyReads {
		if n, err := r.Read(buf); n > 0 || err != nil {
			return n, err
		}
	}

	return 0, io.ErrNoProgress
}

// readFull fills buf from r, or returns the error that stopped it.
//
// Unlike [io.ReadFull], it does not loop forever on a reader that returns nothing,
// and it returns [io.EOF] even after a partial read.
func readFull(r io.Reader, buf []byte) error {
	for len(buf) > 0 {
		n, err := readSome(r, buf)
		buf = buf[n:]
		if err != nil && len(buf) > 0 {
			return err
		}
	}

	return nil
}

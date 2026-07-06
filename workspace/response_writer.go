// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"sync/atomic"
)

const (
	noWritten     = -1
	defaultStatus = http.StatusOK
)

// ResponseWriter ...
type ResponseWriter interface {
	http.ResponseWriter
	http.Flusher
	http.Hijacker
	http.CloseNotifier

	// Status returns the HTTP response status code of the current request.
	Status() int

	// Size returns the number of bytes already written into the response body.
	Size() int

	// WriteString writes the string into the response body.
	WriteString(string) (int, error)

	// Written returns true if the response body was already written.
	Written() bool

	// WriteHeaderNow forces to write the HTTP header (status code + headers).
	WriteHeaderNow()

	// ResponseWriter returns the underlying http.ResponseWriter.
	ResponseWriter() http.ResponseWriter
}

type responseWriterState struct {
	size   int32
	status int32
}

type responseWriter struct {
	http.ResponseWriter
	state    *responseWriterState
	original *responseWriter
}

var _ ResponseWriter = &responseWriter{}

func (w *responseWriter) reset(writer http.ResponseWriter) {
	w.ResponseWriter = writer
	w.state = &responseWriterState{
		size:   noWritten,
		status: defaultStatus,
	}
	w.original = w
}

func (w *responseWriter) isCopy() bool {
	return w.original != nil && w != w.original
}

func (w *responseWriter) WriteHeader(code int) {
	if w.isCopy() {
		return
	}
	if code > 0 && w.Status() != code {
		if w.Written() {
			debugPrint("[WARNING] Headers were already written. Wanted to write %d, already written %d", code, w.Status())
		}
		if w.state != nil {
			atomic.StoreInt32(&w.state.status, int32(code))
		}
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *responseWriter) WriteHeaderNow() {
	if w.isCopy() {
		return
	}
	if !w.Written() {
		if w.state != nil {
			atomic.StoreInt32(&w.state.size, 0)
		}
		w.ResponseWriter.WriteHeader(w.Status())
	}
}

func (w *responseWriter) Write(data []byte) (n int, err error) {
	if w.isCopy() {
		return 0, io.ErrClosedPipe
	}
	if !w.Written() {
		w.WriteHeaderNow()
	}
	n, err = w.ResponseWriter.Write(data)
	if w.state != nil {
		atomic.AddInt32(&w.state.size, int32(n))
	}
	return
}

func (w *responseWriter) WriteString(s string) (n int, err error) {
	if w.isCopy() {
		return 0, io.ErrClosedPipe
	}
	if !w.Written() {
		w.WriteHeaderNow()
	}
	n, err = io.WriteString(w.ResponseWriter, s)
	if w.state != nil {
		atomic.AddInt32(&w.state.size, int32(n))
	}
	return
}

func (w *responseWriter) Status() int {
	if w.state == nil {
		return defaultStatus
	}
	return int(atomic.LoadInt32(&w.state.status))
}

func (w *responseWriter) Size() int {
	if w.state == nil {
		return noWritten
	}
	return int(atomic.LoadInt32(&w.state.size))
}

func (w *responseWriter) Written() bool {
	if w.state == nil {
		return false
	}
	return atomic.LoadInt32(&w.state.size) != noWritten
}

// Hijack implements the http.Hijacker interface.
func (w *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if w.isCopy() {
		return nil, nil, http.ErrNotSupported
	}
	if hijacked, ok := w.ResponseWriter.(http.Hijacker); ok {
		return hijacked.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

// CloseNotify implements the http.CloseNotifier interface.
func (w *responseWriter) CloseNotify() <-chan bool {
	if w.isCopy() {
		return nil
	}
	if notifier, ok := w.ResponseWriter.(http.CloseNotifier); ok {
		return notifier.CloseNotify()
	}
	return nil
}

// Flush implements the http.Flusher interface.
func (w *responseWriter) Flush() {
	if w.isCopy() {
		return
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *responseWriter) ResponseWriter() http.ResponseWriter {
	return w.ResponseWriter
}

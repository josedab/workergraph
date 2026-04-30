// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
)

func testEnvelope(entityType, entityID, severity string) domain.Envelope {
	return domain.Envelope{
		EventID:    "evt-test",
		EntityType: entityType,
		EntityID:   entityID,
		EventType:  "test",
		OccurredAt: time.Now(),
		Normalized: domain.NormalizedData{QueueID: entityID},
		SourceMetadata: map[string]interface{}{
			"severity": severity,
		},
	}
}

func TestWebSocketHandler_RejectsNonUpgrade(t *testing.T) {
	eb := bus.New(10)
	handler := NewWebSocketHandler(eb, false, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/ws", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-upgrade request, got %d", rr.Code)
	}
}

func TestWebSocketHandler_RequiresSecKey(t *testing.T) {
	eb := bus.New(10)
	handler := NewWebSocketHandler(eb, false, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/ws", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing Sec-WebSocket-Key, got %d", rr.Code)
	}
}

func TestWsFilterUpdate_EmptyFields(t *testing.T) {
	// Verify empty filter matches all envelopes (same as SSE behavior)
	eb := bus.New(10)
	_ = NewWebSocketHandler(eb, false, nil)

	// matchesWSFilter should behave same as matchesFilter
	env := testEnvelope("queue", "q-1", "sev1")
	if !matchesWSFilter(env, "", "", "") {
		t.Error("empty filter should match all envelopes")
	}
	if !matchesWSFilter(env, "queue", "", "") {
		t.Error("matching entity_type should pass")
	}
	if matchesWSFilter(env, "worker", "", "") {
		t.Error("non-matching entity_type should not pass")
	}
}

func newConnPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	ch := make(chan net.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		ch <- c
	}()

	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	server := <-ch
	t.Cleanup(func() { server.Close() })
	return server, client
}

func readRawFrame(r io.Reader) (opcode byte, payload []byte, err error) {
	header := make([]byte, 2)
	if _, err = io.ReadFull(r, header); err != nil {
		return 0, nil, err
	}
	opcode = header[0] & 0x0f
	masked := header[1]&0x80 != 0
	length := int64(header[1] & 0x7f)

	switch length {
	case 126:
		ext := make([]byte, 2)
		if _, err = io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}
		length = int64(ext[0])<<8 | int64(ext[1])
	case 127:
		ext := make([]byte, 8)
		if _, err = io.ReadFull(r, ext); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext))
	}

	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload = make([]byte, length)
	if _, err = io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return opcode, payload, nil
}

func TestWriteFrame_SmallPayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}
	payload := []byte("hello")

	go ws.writeFrame(wsOpText, payload)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	opcode, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if opcode != wsOpText {
		t.Fatalf("opcode = %d, want %d", opcode, wsOpText)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("payload = %q, want %q", data, payload)
	}
}

func TestWriteFrame_MediumPayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}
	payload := make([]byte, 300)
	for i := range payload {
		payload[i] = byte(i % 256)
	}

	go ws.writeFrame(wsOpText, payload)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("payload mismatch, got len=%d", len(data))
	}
}

func TestWriteFrame_LargePayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}
	payload := make([]byte, 70000)
	for i := range payload {
		payload[i] = byte(i % 256)
	}

	go ws.writeFrame(wsOpText, payload)

	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(data) != len(payload) {
		t.Fatalf("len = %d, want %d", len(data), len(payload))
	}
}

func TestWriteFrame_ZeroPayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}

	go ws.writeFrame(wsOpText, nil)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("expected empty, got len=%d", len(data))
	}
}

func TestWriteFrame_Exactly126Bytes(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}
	payload := bytes.Repeat([]byte("A"), 126)

	go ws.writeFrame(wsOpText, payload)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(data) != 126 {
		t.Fatalf("expected 126 bytes, got %d", len(data))
	}
}

func TestWriteFrame_BinaryOpcode(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: server}
	payload := []byte{0x00, 0xFF, 0x42}

	go ws.writeFrame(2, payload)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	opcode, data, err := readRawFrame(client)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if opcode != 2 {
		t.Fatalf("opcode = %d, want 2", opcode)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("payload mismatch")
	}
}

func writeRawFrameTo(w io.Writer, opcode byte, payload []byte, masked bool) {
	frame := make([]byte, 0, 2+8+4+len(payload))
	frame = append(frame, 0x80|opcode)

	l := len(payload)
	var maskBit byte
	if masked {
		maskBit = 0x80
	}
	switch {
	case l <= 125:
		frame = append(frame, maskBit|byte(l))
	case l <= 65535:
		frame = append(frame, maskBit|126, byte(l>>8), byte(l))
	default:
		frame = append(frame, maskBit|127)
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, uint64(l))
		frame = append(frame, buf...)
	}

	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	if masked {
		frame = append(frame, mask[:]...)
	}
	maskedPayload := make([]byte, len(payload))
	copy(maskedPayload, payload)
	if masked {
		for i := range maskedPayload {
			maskedPayload[i] ^= mask[i%4]
		}
	}
	frame = append(frame, maskedPayload...)
	w.Write(frame)
}

func TestReadFrame_UnmaskedPayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: client}
	payload := []byte("test data")

	go writeRawFrameTo(server, wsOpText, payload, false)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	opcode, data, err := ws.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if opcode != wsOpText {
		t.Fatalf("opcode = %d, want %d", opcode, wsOpText)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("payload = %q, want %q", data, payload)
	}
}

func TestReadFrame_MaskedPayload(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: client}
	payload := []byte("masked data")

	go writeRawFrameTo(server, wsOpText, payload, true)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := ws.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("payload = %q, want %q", data, payload)
	}
}

func TestReadFrame_SizeLimit(t *testing.T) {
	server, client := newConnPair(t)
	ws := &wsConn{conn: client}

	// Write a frame claiming >1MB payload
	go func() {
		frame := []byte{0x81, 127}
		buf := make([]byte, 8)
		binary.BigEndian.PutUint64(buf, 2<<20)
		frame = append(frame, buf...)
		server.Write(frame)
	}()

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := ws.readFrame()
	if err == nil {
		t.Fatal("expected error for frame > 1MB")
	}
}

func TestWriteReadFrame_RoundTrip(t *testing.T) {
	server, client := newConnPair(t)
	wsWrite := &wsConn{conn: server}
	wsRead := &wsConn{conn: client}
	payload := []byte("round trip test payload")

	go wsWrite.writeFrame(wsOpText, payload)

	client.SetReadDeadline(time.Now().Add(2 * time.Second))
	opcode, data, err := wsRead.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if opcode != wsOpText {
		t.Fatalf("opcode = %d, want %d", opcode, wsOpText)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("round-trip mismatch: got %q", data)
	}
}

// Package callmedia carries an authenticated stream over SRTP.
//
// The Yandex SBC that anchors the call transcodes Opus destructively, so
// arbitrary tunnelled payloads do not survive an Opus media leg. G.711 (PCMU)
// is a bit-exact, table-based law, so the sample bytes pass through unchanged;
// the SBC only re-chunks the stream into fixed 160-byte (20 ms) frames. We
// therefore treat the media leg as a continuous byte pipe (constant 64 kbit/s)
// rather than a packet channel: a framing layer (sync word + length + CRC)
// re-delimits our logical frames out of the re-chunked stream, and KCP runs on
// top to provide a reliable ordered conn.
//
// The 64 kbit/s ceiling is fixed by G.711, so the transport minimises overhead
// and latency to make it usable: a derived nonce prefix keeps only an 8-byte
// counter on the wire, a larger KCP MTU amortises the fixed per-frame cost, a
// short send queue avoids bufferbloat, and small (ACK/DNS) packets are given
// priority so interactive traffic stays responsive under a bulk transfer.
package callmedia

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/srtp/v3"
	kcp "github.com/xtaci/kcp-go/v5"
	"golang.org/x/crypto/chacha20poly1305"
)

const profile = "AES_CM_128_HMAC_SHA1_80"

const (
	g711FrameBytes = 160                   // G.711 payload per 20 ms frame
	g711Interval   = 20 * time.Millisecond // SBC-expected media cadence
	g711TSStep     = 160                   // 8 kHz * 20 ms

	kcpMTU     = 512                     // larger packets amortise per-frame overhead
	nonceWire  = 8                       // on-wire nonce counter; prefix is derived
	nonceFull  = 24                      // XChaCha20-Poly1305 nonce
	aeadTag    = 16                      // Poly1305 tag
	hiPriority = 128                     // KCP packets up to this size jump the queue

	maxFramePayload = nonceWire + kcpMTU + aeadTag
	minFramePayload = nonceWire + aeadTag
	maxTxQueue      = 8192 // ~1 s of media; short to avoid bufferbloat, then drop
	rxFrameQueue    = 256
)

// syncWord delimits a logical frame inside the re-chunked byte stream. It is
// not a secret: the CRC and the AEAD open decide whether a candidate is real.
var syncWord = []byte{0x16, 0x9e, 0x53, 0xc1}

// filler keeps the media leg continuous when there is nothing to send, so the
// SBC never injects comfort noise mid-stream. A rolling pattern reads as noise
// (no DC tone for VAD) and never contains syncWord, so the receiver skips it.
var filler [g711FrameBytes]byte

func init() {
	for i := range filler {
		filler[i] = byte(i)
	}
}

type Remote struct {
	Address   *net.UDPAddr
	Key       []byte
	CryptoTag int
	RTCPMux   bool
}

func ParseSDP(s string) (Remote, error) {
	var r Remote
	var ip net.IP
	port := 0
	audio := false
	audioCount := 0
	if len(s) > 65536 {
		return r, errors.New("SDP exceeds limit")
	}
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if strings.HasPrefix(line, "m=") {
			audio = f[0] == "m=audio"
			if audio {
				audioCount++
				if len(f) < 4 || f[2] != "RTP/SAVP" {
					return r, errors.New("unsupported media profile")
				}
				port, _ = strconv.Atoi(f[1])
			}
		}
		if f[0] == "c=IN" && len(f) == 3 && (audio || ip == nil) {
			ip = net.ParseIP(f[2])
		}
		if audio && line == "a=rtcp-mux" {
			r.RTCPMux = true
		}
		if audio && strings.HasPrefix(line, "a=crypto:") && len(f) >= 3 && f[1] == profile {
			r.CryptoTag, _ = strconv.Atoi(strings.TrimPrefix(f[0], "a=crypto:"))
			v := strings.Split(strings.TrimPrefix(f[2], "inline:"), "|")[0]
			r.Key, _ = base64.StdEncoding.DecodeString(v)
		}
	}
	if audioCount != 1 || ip == nil || ip.IsUnspecified() || port < 1 || port > 65535 || len(r.Key) != 30 || r.CryptoTag < 1 {
		return r, errors.New("unsupported SRTP SDP")
	}
	r.Address = &net.UDPAddr{IP: ip, Port: port}
	return r, nil
}

type Endpoint struct {
	socket                          *net.UDPConn
	ip                              string
	key                             []byte
	out, in                         *srtp.Context
	seal, open                      cipher.AEAD
	sealPrefix, openPrefix          [16]byte // derived nonce prefixes; only the counter is sent
	remote                          *net.UDPAddr
	nonceCounter                    uint64
	seq                             uint16
	timestamp, ssrc                 uint32
	closeOnce                       sync.Once
	done                            chan struct{}
	configured                      bool
	txMu                            sync.Mutex
	txHi, txLo                      [][]byte // outgoing frames; hi (ACK/DNS) drains first
	txPending                       []byte   // residual bytes of the frame being streamed
	txQueued                        int      // bytes queued in txHi+txLo, for the cap
	rxBuf                           []byte   // reassembly buffer, owned by receiver goroutine
	rxFrames                        chan []byte
	Tx, Rx, Authenticated, Rejected atomic.Uint64
	TxBytes, RxBytes                atomic.Uint64 // tunnelled goodput, for telemetry
}

func New(localIP string) (*Endpoint, error) {
	if net.ParseIP(localIP) == nil {
		return nil, errors.New("local SDP address must be an IP")
	}
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil, err
	}
	e := &Endpoint{socket: socket, ip: localIP, key: make([]byte, 30), done: make(chan struct{}), rxFrames: make(chan []byte, rxFrameQueue)}
	var random [12]byte
	if _, err = rand.Read(e.key); err == nil {
		_, err = rand.Read(random[:])
	}
	if err != nil {
		socket.Close()
		return nil, err
	}
	e.ssrc = binary.BigEndian.Uint32(random[0:4])
	e.timestamp = binary.BigEndian.Uint32(random[4:8])
	e.seq = binary.BigEndian.Uint16(random[8:10])
	e.out, err = srtp.CreateContext(e.key[:16], e.key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80)
	if err != nil {
		socket.Close()
		return nil, err
	}
	return e, nil
}
func (e *Endpoint) SDP(tag int, mux bool) string {
	m := ""
	if mux {
		m = "a=rtcp-mux\r\n"
	}
	return fmt.Sprintf("v=0\r\no=- %d 1 IN IP4 %s\r\ns=AliceRTC\r\nc=IN IP4 %s\r\nt=0 0\r\nm=audio %d RTP/SAVP 0\r\na=rtpmap:0 PCMU/8000\r\na=ptime:20\r\na=sendrecv\r\na=crypto:%d %s inline:%s\r\n%s", time.Now().Unix(), e.ip, e.ip, e.socket.LocalAddr().(*net.UDPAddr).Port, tag, profile, base64.StdEncoding.EncodeToString(e.key), m)
}
func derive(key []byte, session, label string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte("AliceRTC-SRTP-v1\x00" + session + "\x00" + label))
	return h.Sum(nil)
}

// Stream requires a fresh server call ID and a separate pairing key.
func (e *Endpoint) Stream(ctx context.Context, remote Remote, key []byte, sessionID string, caller bool) (net.Conn, error) {
	if e.configured || remote.Address == nil || len(remote.Key) != 30 || len(key) != 32 || len(sessionID) < 16 || len(sessionID) > 128 {
		return nil, errors.New("invalid call transport configuration")
	}
	e.configured = true
	e.remote = remote.Address
	var err error
	e.in, err = srtp.CreateContext(remote.Key[:16], remote.Key[16:], srtp.ProtectionProfileAes128CmHmacSha1_80, srtp.SRTPReplayProtection(1024))
	if err != nil {
		return nil, err
	}
	outgoing, incoming := "caller-to-callee", "callee-to-caller"
	if !caller {
		outgoing, incoming = incoming, outgoing
	}
	e.seal, err = chacha20poly1305.NewX(derive(key, sessionID, outgoing))
	if err != nil {
		return nil, err
	}
	e.open, err = chacha20poly1305.NewX(derive(key, sessionID, incoming))
	if err != nil {
		return nil, err
	}
	copy(e.sealPrefix[:], derive(key, sessionID, outgoing+"-nonce"))
	copy(e.openPrefix[:], derive(key, sessionID, incoming+"-nonce"))
	conv := binary.LittleEndian.Uint32(derive(key, sessionID, "conversation")[:4])
	if conv == 0 {
		conv = 1
	}
	conn, err := kcp.NewConn4(conv, e.remote, nil, 0, 0, true, e)
	if err != nil {
		return nil, err
	}
	conn.SetStreamMode(true)
	conn.SetNoDelay(1, 20, 2, 1)
	conn.SetWindowSize(64, 128)
	conn.SetACKNoDelay(true)
	conn.SetMtu(kcpMTU)
	go func() {
		select {
		case <-ctx.Done():
			e.Close()
		case <-e.done:
		}
	}()
	go e.sender()
	go e.receiver()
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline)
	var challenge [32]byte
	if caller {
		copy(challenge[:16], []byte("ALICE-CALL-v1"))
		if _, err = rand.Read(challenge[16:]); err == nil {
			err = writeFull(conn, challenge[:])
		}
		var answer [32]byte
		if err == nil {
			_, err = io.ReadFull(conn, answer[:])
		}
		if err == nil && !bytes.Equal(answer[:], challenge[:]) {
			err = errors.New("peer confirmation mismatch")
		}
	} else {
		_, err = io.ReadFull(conn, challenge[:])
		if err == nil && !bytes.Equal(challenge[:16], append([]byte("ALICE-CALL-v1"), 0, 0, 0)) {
			err = errors.New("peer protocol mismatch")
		}
		if err == nil {
			err = writeFull(conn, challenge[:])
		}
	}
	if err != nil {
		conn.Close()
		return nil, errors.New("authenticated call handshake failed")
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}
func writeFull(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

// pullFrameLocked returns the next frame to stream, preferring the hi-priority
// queue so ACK/DNS-sized packets overtake a bulk transfer. Caller holds txMu.
func (e *Endpoint) pullFrameLocked() []byte {
	if len(e.txHi) > 0 {
		f := e.txHi[0]
		e.txHi = e.txHi[1:]
		e.txQueued -= len(f)
		return f
	}
	if len(e.txLo) > 0 {
		f := e.txLo[0]
		e.txLo = e.txLo[1:]
		e.txQueued -= len(f)
		return f
	}
	return nil
}

// sender paces a constant 64 kbit/s PCMU stream: one 160-byte frame every
// 20 ms, filled from the priority queues and padded with filler when idle.
// Whole frames are committed to txPending before transmit, so a frame is never
// split mid-stream by a higher-priority one.
func (e *Endpoint) sender() {
	t := time.NewTicker(g711Interval)
	defer t.Stop()
	out := make([]byte, g711FrameBytes)
	for {
		select {
		case <-e.done:
			return
		case <-t.C:
			e.txMu.Lock()
			for len(e.txPending) < g711FrameBytes {
				f := e.pullFrameLocked()
				if f == nil {
					break
				}
				e.txPending = append(e.txPending, f...)
			}
			if len(e.txPending) < g711FrameBytes {
				e.txPending = append(e.txPending, filler[:g711FrameBytes-len(e.txPending)]...)
			}
			copy(out, e.txPending[:g711FrameBytes])
			e.txPending = e.txPending[g711FrameBytes:]
			if len(e.txPending) == 0 {
				e.txPending = nil
			}
			e.txMu.Unlock()
			packet := rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 0, SequenceNumber: e.seq, Timestamp: e.timestamp, SSRC: e.ssrc}, Payload: out}
			e.seq++
			e.timestamp += g711TSStep
			raw, err := packet.Marshal()
			if err != nil {
				continue
			}
			encrypted, err := e.out.EncryptRTP(nil, raw, nil)
			if err != nil {
				continue
			}
			if _, err = e.socket.WriteToUDP(encrypted, e.remote); err == nil {
				e.Tx.Add(1)
			}
		}
	}
}

// encodeFrame wraps one sealed payload: sync | len(2) | payload | crc32(4),
// where crc covers len||payload.
func encodeFrame(payload []byte) []byte {
	out := make([]byte, 0, len(syncWord)+2+len(payload)+4)
	out = append(out, syncWord...)
	out = binary.BigEndian.AppendUint16(out, uint16(len(payload)))
	out = append(out, payload...)
	crc := crc32.ChecksumIEEE(out[len(syncWord):])
	return binary.BigEndian.AppendUint32(out, crc)
}

func (e *Endpoint) WriteTo(p []byte, addr net.Addr) (int, error) {
	if e.remote == nil || addr.String() != e.remote.String() {
		return 0, errors.New("invalid call packet destination")
	}
	if len(p) > kcpMTU {
		return 0, errors.New("call packet exceeds MTU")
	}
	e.txMu.Lock()
	defer e.txMu.Unlock()
	if e.txQueued > maxTxQueue {
		return len(p), nil // link saturated; drop and let KCP retransmit
	}
	var wire [nonceWire]byte
	binary.BigEndian.PutUint64(wire[:], e.nonceCounter)
	e.nonceCounter++
	var nonce [nonceFull]byte
	copy(nonce[:16], e.sealPrefix[:])
	copy(nonce[16:], wire[:])
	payload := append([]byte{}, wire[:]...)
	payload = e.seal.Seal(payload, nonce[:], p, nil)
	frame := encodeFrame(payload)
	if len(p) <= hiPriority {
		e.txHi = append(e.txHi, frame)
	} else {
		e.txLo = append(e.txLo, frame)
	}
	e.txQueued += len(frame)
	e.TxBytes.Add(uint64(len(p)))
	return len(p), nil
}

// receiver owns the socket and rxBuf: it decrypts each inbound PCMU frame,
// appends the sample bytes to the reassembly buffer, and extracts whole
// logical frames into rxFrames.
func (e *Endpoint) receiver() {
	buffer := make([]byte, 2048)
	for {
		n, source, err := e.socket.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		if !source.IP.Equal(e.remote.IP) {
			continue
		}
		e.Rx.Add(1)
		raw, err := e.in.DecryptRTP(nil, buffer[:n], nil)
		if err != nil {
			continue
		}
		var packet rtp.Packet
		if packet.Unmarshal(raw) != nil {
			continue
		}
		e.rxBuf = append(e.rxBuf, packet.Payload...)
		e.extract()
	}
}

// extract pulls every complete, CRC-valid logical frame out of rxBuf, skipping
// filler and any bytes corrupted by frame loss until the next valid sync.
func (e *Endpoint) extract() {
	for {
		i := bytes.Index(e.rxBuf, syncWord)
		if i < 0 {
			if n := len(e.rxBuf); n > len(syncWord)-1 {
				e.rxBuf = e.rxBuf[n-(len(syncWord)-1):] // keep a possible partial sync
			}
			return
		}
		if i > 0 {
			e.rxBuf = e.rxBuf[i:]
		}
		if len(e.rxBuf) < len(syncWord)+2 {
			return
		}
		ln := int(binary.BigEndian.Uint16(e.rxBuf[len(syncWord) : len(syncWord)+2]))
		if ln < minFramePayload || ln > maxFramePayload {
			e.rxBuf = e.rxBuf[1:] // false sync
			continue
		}
		total := len(syncWord) + 2 + ln + 4
		if len(e.rxBuf) < total {
			if len(e.rxBuf) > maxFramePayload+32 {
				e.rxBuf = e.rxBuf[1:] // stale sync that never completes
				continue
			}
			return
		}
		body := e.rxBuf[len(syncWord) : len(syncWord)+2+ln]
		want := binary.BigEndian.Uint32(e.rxBuf[len(syncWord)+2+ln : total])
		if crc32.ChecksumIEEE(body) != want {
			e.rxBuf = e.rxBuf[1:] // false sync or corrupted frame
			continue
		}
		payload := append([]byte{}, e.rxBuf[len(syncWord)+2:len(syncWord)+2+ln]...)
		select {
		case e.rxFrames <- payload:
		default: // reader is behind; drop and let KCP retransmit
		}
		e.rxBuf = e.rxBuf[total:]
	}
}

func (e *Endpoint) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		select {
		case <-e.done:
			return 0, nil, net.ErrClosed
		case payload := <-e.rxFrames:
			var nonce [nonceFull]byte
			copy(nonce[:16], e.openPrefix[:])
			copy(nonce[16:], payload[:nonceWire])
			plain, err := e.open.Open(nil, nonce[:], payload[nonceWire:], nil)
			if err != nil {
				e.Rejected.Add(1)
				continue
			}
			if len(plain) > len(p) {
				continue
			}
			copy(p, plain)
			e.Authenticated.Add(1)
			e.RxBytes.Add(uint64(len(plain)))
			return len(plain), e.remote, nil
		}
	}
}
func (e *Endpoint) Close() error {
	var err error
	e.closeOnce.Do(func() { close(e.done); err = e.socket.Close() })
	return err
}
func (e *Endpoint) LocalAddr() net.Addr                { return e.socket.LocalAddr() }
func (e *Endpoint) SetDeadline(t time.Time) error      { return e.socket.SetDeadline(t) }
func (e *Endpoint) SetReadDeadline(t time.Time) error  { return e.socket.SetReadDeadline(t) }
func (e *Endpoint) SetWriteDeadline(t time.Time) error { return e.socket.SetWriteDeadline(t) }

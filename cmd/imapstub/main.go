// Command imapstub is a tiny in-process IMAP server used only for local
// end-to-end testing of the CRM inbox polling. It accepts the login
// "stub"/"stubpass" and serves two canned messages in INBOX.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"sync"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend"
	"github.com/emersion/go-imap/backend/memory"
	"github.com/emersion/go-imap/server"
)

func message(uid uint32, raw string) *memory.Message {
	return &memory.Message{
		Uid:   uid,
		Date:  time.Now().UTC(),
		Flags: []string{},
		Size:  uint32(len(raw)),
		Body:  []byte(raw),
	}
}

func rawMessages() []string {
	now := time.Now().UTC().Format(time.RFC1123Z)
	return []string{
		"From: Alice Sender <alice@example.com>\r\n" +
			"To: me@company.com\r\n" +
			"Subject: Pricing question\r\n" +
			"Message-ID: <m1@example.com>\r\n" +
			"Date: " + now + "\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"\r\n" +
			"Hi, what does the pro plan cost?\r\n",
		"From: Bob Buyer <bob@example.com>\r\n" +
			"To: me@company.com\r\n" +
			"Subject: Re: Pricing question\r\n" +
			"Message-ID: <m2@example.com>\r\n" +
			"In-Reply-To: <m1@example.com>\r\n" +
			"References: <m1@example.com>\r\n" +
			"Date: " + now + "\r\n" +
			"Content-Type: multipart/alternative; boundary=\"bb\"\r\n" +
			"\r\n" +
			"--bb\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"\r\n" +
			"Thanks!\r\n" +
			"--bb\r\n" +
			"Content-Type: text/html; charset=UTF-8\r\n" +
			"\r\n" +
			"<p>Thanks!</p>\r\n" +
			"--bb--\r\n",
	}
}

// stubBackend wraps the memory backend and seeds INBOX on first login.
type stubBackend struct {
	mu    sync.Mutex
	inner *memory.Backend
}

func (b *stubBackend) Login(info *imap.ConnInfo, username, password string) (backend.User, error) {
	if username != "stub" || password != "stubpass" {
		return nil, fmt.Errorf("bad username or password")
	}
	u, err := b.inner.Login(info, "username", "password")
	if err != nil {
		return nil, err
	}
	mu := u.(*memory.User)
	mbox, err := mu.GetMailbox("INBOX")
	if err != nil {
		return nil, err
	}
	mm := mbox.(*memory.Mailbox)
	b.mu.Lock()
	if len(mm.Messages) <= 1 { // memory.New() pre-seeds one message
		for i, raw := range rawMessages() {
			mm.Messages = append(mm.Messages, message(uint32(100+i), raw))
		}
		log.Printf("seeded INBOX with %d stub messages", len(mm.Messages))
	}
	b.mu.Unlock()
	return u, nil
}

func (b *stubBackend) AnonymousLogin(info *imap.ConnInfo) (backend.User, error) {
	return nil, fmt.Errorf("anonymous login disabled")
}

// selfSignedTLSConfig builds an in-memory self-signed certificate so the
// stub can offer STARTTLS on loopback without any files on disk.
func selfSignedTLSConfig() *tls.Config {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "imapstub.local"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost", "imapstub.local"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		log.Fatal(err)
	}
	cert := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
}

func main() {
	port := "1993"
	if len(os.Args) > 1 {
		port = os.Args[1]
	}
	be := &stubBackend{inner: memory.New()}
	s := server.New(be)
	s.AllowInsecureAuth = true
	// Advertise STARTTLS so SSRF-safe clients can upgrade a plaintext
	// connection (dev-only, loopback; self-signed cert generated in memory).
	s.TLSConfig = selfSignedTLSConfig()
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("imapstub listening on 127.0.0.1:%s (login stub/stubpass)", port)
	_ = bytes.MinRead
	if err := s.Serve(ln); err != nil {
		log.Fatal(err)
	}
}

// Package push sends Web Push notifications (RFC 8030) with VAPID (RFC 8292)
// and aes128gcm payload encryption (RFC 8291), using only the standard library.
//
// Nothing passes through a third party in readable form: the push service
// (Apple, Google, Mozilla) only sees the encrypted payload.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Keys is the server's VAPID key pair.
type Keys struct {
	priv *ecdsa.PrivateKey
	// Public is the uncompressed P-256 public key, base64url: the
	// applicationServerKey the browser subscribes with.
	Public string
}

// NewKeys generates a key pair.
func NewKeys() (*Keys, string, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, "", err
	}
	k, err := ParseKeys(b64.EncodeToString(der))
	return k, b64.EncodeToString(der), err
}

// ParseKeys loads a key pair saved by NewKeys (base64url PKCS#8).
func ParseKeys(s string) (*Keys, error) {
	der, err := b64.DecodeString(s)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	priv, ok := k.(*ecdsa.PrivateKey)
	if !ok || priv.Curve != elliptic.P256() {
		return nil, errors.New("not a P-256 key")
	}
	pub, err := priv.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	return &Keys{priv: priv, Public: b64.EncodeToString(pub.Bytes())}, nil
}

// vapidJWT signs the ES256 token for the push service at aud.
func (k *Keys) vapidJWT(aud, subject string, exp time.Time) (string, error) {
	hdr := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": aud, "exp": exp.Unix(), "sub": subject})
	signing := hdr + "." + b64.EncodeToString(claims)
	h := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + b64.EncodeToString(sig), nil
}

// Subscription is what the browser's PushManager returned.
type Subscription struct {
	Endpoint string
	P256DH   string // base64url
	Auth     string // base64url
}

// Message is the JSON the service worker receives.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
}

// Gone means the subscription no longer exists (the device unsubscribed or
// the app was removed); delete it.
var Gone = errors.New("subscription is gone")

type Sender struct {
	Keys    *Keys
	Subject string // mailto: or https: contact for the push service
	Client  *http.Client
	Now     func() time.Time
}

// Send delivers one message. TTL is how long the push service may hold it if
// the device is offline.
func (s *Sender) Send(ctx context.Context, sub Subscription, m Message, ttl time.Duration) error {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" {
		return fmt.Errorf("bad endpoint")
	}
	uaPub, err := b64.DecodeString(strings.TrimRight(sub.P256DH, "="))
	if err != nil {
		return fmt.Errorf("bad p256dh: %w", err)
	}
	auth, err := b64.DecodeString(strings.TrimRight(sub.Auth, "="))
	if err != nil {
		return fmt.Errorf("bad auth: %w", err)
	}
	payload, _ := json.Marshal(m)
	body, err := Encrypt(payload, uaPub, auth, nil, nil)
	if err != nil {
		return err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	jwt, err := s.Keys.vapidJWT(u.Scheme+"://"+u.Host, s.Subject, now().Add(12*time.Hour))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", fmt.Sprint(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	if m.Tag != "" {
		req.Header.Set("Topic", topic(m.Tag)) // a newer reminder replaces an undelivered older one
	}
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+s.Keys.Public)
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return Gone
	default:
		return fmt.Errorf("push service: %d %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
}

// topic keeps a Topic header within the allowed 32 URL-safe characters.
func topic(tag string) string {
	var b strings.Builder
	for _, r := range tag {
		if b.Len() == 32 {
			break
		}
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Encrypt implements RFC 8291 (aes128gcm, one record). asPriv and salt are
// generated when nil; tests pass fixed values.
func Encrypt(plaintext, uaPub, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	curve := ecdh.P256()
	ua, err := curve.NewPublicKey(uaPub)
	if err != nil {
		return nil, fmt.Errorf("bad device key: %w", err)
	}
	if len(authSecret) != 16 {
		return nil, errors.New("auth secret must be 16 bytes")
	}
	if asPriv == nil {
		if asPriv, err = curve.GenerateKey(rand.Reader); err != nil {
			return nil, err
		}
	}
	if salt == nil {
		salt = make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return nil, err
		}
	}
	asPub := asPriv.PublicKey().Bytes()
	shared, err := asPriv.ECDH(ua)
	if err != nil {
		return nil, err
	}
	keyInfo := "WebPush: info\x00" + string(uaPub) + string(asPub)
	ikm, err := hkdf.Key(sha256.New, shared, authSecret, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	const rs = 4096
	if len(plaintext)+1+16 > rs {
		return nil, errors.New("payload too large")
	}
	record := gcm.Seal(nil, nonce, append(append([]byte{}, plaintext...), 0x02), nil) // 0x02: last record

	out := make([]byte, 0, 16+4+1+len(asPub)+len(record))
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, rs)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return append(out, record...), nil
}

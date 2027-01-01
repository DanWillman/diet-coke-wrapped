// Package access validates Cloudflare Access JWTs (the Cf-Access-Jwt-Assertion
// header), so requests that bypass Cloudflare are rejected.
package access

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Validator struct {
	Issuer   string // https://<team>.cloudflareaccess.com
	Audience string // the application's AUD tag
	CertsURL string // defaults to Issuer + /cdn-cgi/access/certs
	Client   *http.Client
	Now      func() time.Time

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	lastAttempt time.Time
}

// RefreshEvery is how long fetched keys are trusted before refetching.
const RefreshEvery = time.Hour

// minRefetch limits refetches triggered by unknown key ids.
const minRefetch = 30 * time.Second

var ErrNoToken = errors.New("no Access token")

func New(issuer, audience string) *Validator {
	return &Validator{Issuer: issuer, Audience: audience}
}

func (v *Validator) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// TokenFromRequest reads the header Cloudflare adds, falling back to the
// CF_Authorization cookie.
func TokenFromRequest(r *http.Request) string {
	if t := r.Header.Get("Cf-Access-Jwt-Assertion"); t != "" {
		return t
	}
	if c, err := r.Cookie("CF_Authorization"); err == nil {
		return c.Value
	}
	return ""
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Iss   string          `json:"iss"`
	Aud   json.RawMessage `json:"aud"`
	Exp   *float64        `json:"exp"`
	Nbf   *float64        `json:"nbf"`
	Email string          `json:"email"`
}

// Validate checks signature (RS256), issuer, audience, expiry and not-before,
// and returns the token's email claim.
func (v *Validator) Validate(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrNoToken
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed token")
	}
	var h header
	if err := decodePart(parts[0], &h); err != nil {
		return "", fmt.Errorf("token header: %w", err)
	}
	if h.Alg != "RS256" {
		return "", fmt.Errorf("unexpected alg %q", h.Alg)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", errors.New("malformed signature")
	}
	key, err := v.key(ctx, h.Kid)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return "", errors.New("bad signature")
	}
	var c claims
	if err := decodePart(parts[1], &c); err != nil {
		return "", fmt.Errorf("token claims: %w", err)
	}
	if strings.TrimSuffix(c.Iss, "/") != strings.TrimSuffix(v.Issuer, "/") {
		return "", fmt.Errorf("wrong issuer %q", c.Iss)
	}
	if !audContains(c.Aud, v.Audience) {
		return "", errors.New("wrong audience")
	}
	now := float64(v.now().Unix())
	const leeway = 60
	if c.Exp == nil || now > *c.Exp+leeway {
		return "", errors.New("token expired")
	}
	if c.Nbf != nil && now+leeway < *c.Nbf {
		return "", errors.New("token not yet valid")
	}
	return c.Email, nil
}

func audContains(raw json.RawMessage, want string) bool {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == want
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, a := range many {
			if a == want {
				return true
			}
		}
	}
	return false
}

func decodePart(s string, dst any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

// key returns the public key for kid, refetching when keys are stale or the
// kid is unknown (keys rotate).
func (v *Validator) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	k, ok := v.keys[kid]
	stale := now.Sub(v.fetchedAt) > RefreshEvery
	if ok && !stale {
		return k, nil
	}
	if now.Sub(v.lastAttempt) >= minRefetch || v.keys == nil {
		v.lastAttempt = now
		if err := v.fetch(ctx); err != nil {
			slog.Warn("fetching Access keys failed", "err", err)
		}
	}
	if k, ok := v.keys[kid]; ok {
		return k, nil // may be a stale key if refetch failed; still within Cloudflare's overlap
	}
	return nil, fmt.Errorf("unknown key id %q", kid)
}

type jwks struct {
	Keys []struct {
		Kid string `json:"kid"`
		Kty string `json:"kty"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func (v *Validator) fetch(ctx context.Context) error {
	url := v.CertsURL
	if url == "" {
		url = strings.TrimSuffix(v.Issuer, "/") + "/cdn-cgi/access/certs"
	}
	client := v.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("certs: HTTP %d", resp.StatusCode)
	}
	var set jwks
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&set); err != nil {
		return fmt.Errorf("certs: %w", err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return errors.New("certs: no usable RSA keys")
	}
	v.keys = keys
	v.fetchedAt = v.now()
	return nil
}

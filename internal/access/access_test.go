package access

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const issuer = "https://team.cloudflareaccess.com"
const aud = "aud-tag-123"

type keyServer struct {
	srv     *httptest.Server
	keys    map[string]*rsa.PrivateKey
	fetches atomic.Int32
}

func newKeyServer(t *testing.T, kids ...string) *keyServer {
	ks := &keyServer{keys: map[string]*rsa.PrivateKey{}}
	for _, k := range kids {
		ks.add(t, k)
	}
	ks.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ks.fetches.Add(1)
		var set jwks
		for kid, k := range ks.keys {
			set.Keys = append(set.Keys, struct {
				Kid string `json:"kid"`
				Kty string `json:"kty"`
				N   string `json:"n"`
				E   string `json:"e"`
			}{kid, "RSA", b64(k.N.Bytes()), b64(big.NewInt(int64(k.E)).Bytes())})
		}
		json.NewEncoder(w).Encode(set)
	}))
	t.Cleanup(ks.srv.Close)
	return ks
}

func (ks *keyServer) add(t *testing.T, kid string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ks.keys[kid] = k
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func sign(t *testing.T, k *rsa.PrivateKey, kid string, claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	c, _ := json.Marshal(claims)
	unsigned := b64(h) + "." + b64(c)
	d := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, d[:])
	if err != nil {
		t.Fatal(err)
	}
	return unsigned + "." + b64(sig)
}

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func good() map[string]any {
	return map[string]any{"iss": issuer, "aud": []string{aud}, "exp": now.Add(time.Hour).Unix(),
		"nbf": now.Add(-time.Minute).Unix(), "email": "owner@example.com"}
}

func validator(ks *keyServer) *Validator {
	v := New(issuer, aud)
	v.CertsURL = ks.srv.URL
	v.Now = func() time.Time { return now }
	return v
}

func TestValidate(t *testing.T) {
	ks := newKeyServer(t, "k1")
	v := validator(ks)
	ctx := context.Background()

	email, err := v.Validate(ctx, sign(t, ks.keys["k1"], "k1", good()))
	if err != nil || email != "owner@example.com" {
		t.Fatalf("good token: %q %v", email, err)
	}

	mutate := map[string]func(map[string]any){
		"expired":      func(c map[string]any) { c["exp"] = now.Add(-time.Hour).Unix() },
		"no exp":       func(c map[string]any) { delete(c, "exp") },
		"future nbf":   func(c map[string]any) { c["nbf"] = now.Add(time.Hour).Unix() },
		"wrong aud":    func(c map[string]any) { c["aud"] = []string{"other"} },
		"wrong issuer": func(c map[string]any) { c["iss"] = "https://evil.cloudflareaccess.com" },
	}
	for name, m := range mutate {
		c := good()
		m(c)
		if _, err := v.Validate(ctx, sign(t, ks.keys["k1"], "k1", c)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	// Signed by a key the server does not publish.
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, err := v.Validate(ctx, sign(t, other, "k1", good())); err == nil {
		t.Error("foreign signature accepted")
	}
	if _, err := v.Validate(ctx, ""); err != ErrNoToken {
		t.Errorf("empty token: %v", err)
	}
	// alg=none style tampering.
	tok := sign(t, ks.keys["k1"], "k1", good())
	h, _ := json.Marshal(map[string]string{"alg": "none", "kid": "k1"})
	if _, err := v.Validate(ctx, b64(h)+tok[len(b64(h)):]); err == nil {
		t.Error("alg none accepted")
	}
	// A single string aud also works.
	c := good()
	c["aud"] = aud
	if _, err := v.Validate(ctx, sign(t, ks.keys["k1"], "k1", c)); err != nil {
		t.Errorf("string aud: %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	ks := newKeyServer(t, "k1")
	v := validator(ks)
	ctx := context.Background()
	if _, err := v.Validate(ctx, sign(t, ks.keys["k1"], "k1", good())); err != nil {
		t.Fatal(err)
	}
	// Cloudflare rotates in a new key; an unknown kid triggers a refetch once
	// the rate limit allows.
	ks.add(t, "k2")
	now = now.Add(time.Minute)
	if _, err := v.Validate(ctx, sign(t, ks.keys["k2"], "k2", good())); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	// Repeated unknown kids don't hammer the certs endpoint.
	before := ks.fetches.Load()
	for i := 0; i < 5; i++ {
		v.Validate(ctx, sign(t, ks.keys["k2"], "nope", good()))
	}
	if ks.fetches.Load()-before > 1 {
		t.Errorf("refetched %d times", ks.fetches.Load()-before)
	}
}

package client

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeIsard simula un servidor Isard cuyos tokens caducan: solo acepta el
// último token emitido por /authentication/login.
type fakeIsard struct {
	logins       atomic.Int32
	currentToken atomic.Value
}

func (f *fakeIsard) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/authentication/login") {
			if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("password") != "secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			n := f.logins.Add(1)
			tok := fmt.Sprintf("token-%d", n)
			f.currentToken.Store(tok)
			io.WriteString(w, tok)
			return
		}

		if r.Header.Get("Authorization") != "Bearer "+f.currentToken.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"error":"unauthorized","description":"Session expired"}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		io.WriteString(w, `{"echo":"`+string(body)+`"}`)
	})
}

func newTestClient(t *testing.T, f *fakeIsard) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(f.handler(t))
	t.Cleanup(srv.Close)
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "", false)
	if err := c.SignIn("form", "default", "admin", "secret"); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	return c
}

func TestReauthOnExpiredToken(t *testing.T) {
	f := &fakeIsard{}
	c := newTestClient(t, f)

	// Simular caducidad: el servidor ya no acepta el token del cliente
	f.currentToken.Store("token-rotated-by-server")

	req, _ := http.NewRequest("PUT", "https://"+c.HostURL+"/api/v4/x", strings.NewReader("payload"))
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, quería 200 tras renovar el token", res.StatusCode)
	}
	if !strings.Contains(string(body), "payload") {
		t.Fatalf("el cuerpo no se reenvió en el reintento: %s", body)
	}
	if got := f.logins.Load(); got != 2 {
		t.Fatalf("logins = %d, quería 2 (inicial + renovación)", got)
	}
	if c.Token != "token-2" {
		t.Fatalf("c.Token = %q, quería el token renovado", c.Token)
	}
}

func TestNoReauthWithoutCredentials(t *testing.T) {
	f := &fakeIsard{}
	f.currentToken.Store("valid")
	srv := httptest.NewTLSServer(f.handler(t))
	defer srv.Close()

	// auth_method "token": no hay credenciales para renovar
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "expired", false)
	req, _ := http.NewRequest("GET", "https://"+c.HostURL+"/api/v4/x", nil)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, quería 401", res.StatusCode)
	}
	if f.logins.Load() != 0 {
		t.Fatalf("no debería intentar login sin credenciales")
	}
}

func TestBadCredentialsDoNotLoop(t *testing.T) {
	f := &fakeIsard{}
	srv := httptest.NewTLSServer(f.handler(t))
	defer srv.Close()

	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "", false)
	if err := c.SignIn("form", "default", "admin", "wrong"); err == nil {
		t.Fatal("SignIn con contraseña incorrecta debería fallar")
	}
}

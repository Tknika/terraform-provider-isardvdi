package client

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIRequest(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v4/items/echo":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
			}
			body, _ := io.ReadAll(r.Body)
			w.Write(body)
		case "/api/v4/item/empty":
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"error":"not_found"}`)
		}
	}))
	defer srv.Close()
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "tok", false)

	var out map[string]string
	if err := c.apiRequest("POST", "/items/echo", map[string]string{"a": "b"}, &out); err != nil {
		t.Fatal(err)
	}
	if out["a"] != "b" {
		t.Fatalf("respuesta = %#v", out)
	}

	if err := c.apiRequest("DELETE", "/item/empty", nil, &out); err != nil {
		t.Fatalf("una respuesta vacía no debería fallar: %v", err)
	}

	err := c.apiRequest("GET", "/item/missing", nil, &out)
	if !IsNotFound(err) {
		t.Fatalf("quería un 404, error = %v", err)
	}
	if !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("el error debería incluir el cuerpo: %v", err)
	}
}

func fakeJWT(t *testing.T, claims interface{}) string {
	t.Helper()
	data, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return "eyJhbGciOiJIUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(data) + ".firma"
}

func TestClaims(t *testing.T) {
	// Isard mete los datos del usuario dentro de "data"
	c := NewClient("x", fakeJWT(t, map[string]interface{}{
		"exp":  1,
		"data": map[string]string{"user_id": "u1", "category_id": "cat", "group_id": "grp", "role_id": "admin"},
	}), false)
	claims, err := c.Claims()
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "u1" || claims.CategoryID != "cat" || claims.GroupID != "grp" || claims.RoleID != "admin" {
		t.Fatalf("claims = %#v", claims)
	}

	// También en la raíz
	c.Token = fakeJWT(t, map[string]string{"user_id": "u2"})
	if claims, err := c.Claims(); err != nil || claims.UserID != "u2" {
		t.Fatalf("claims = %#v, err = %v", claims, err)
	}

	c.Token = "no-es-un-jwt"
	if _, err := c.Claims(); err == nil {
		t.Fatal("un token que no es JWT debería dar error")
	}
}

func TestFlexString(t *testing.T) {
	var m struct {
		A FlexString `json:"a"`
		B FlexString `json:"b"`
		C FlexString `json:"c"`
	}
	if err := json.Unmarshal([]byte(`{"a":"https://x/y.iso","b":false,"c":null}`), &m); err != nil {
		t.Fatal(err)
	}
	if m.A != "https://x/y.iso" || m.B != "" || m.C != "" {
		t.Fatalf("%#v", m)
	}
}

func TestTableHelpers(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v4/admin/items/table/qos_net":
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			if req["id"] == "q1" {
				io.WriteString(w, `{"id":"q1","name":"Q1","bandwidth":{"inbound":{"@average":100}}}`)
				return
			}
			// Isard responde 200 con id null cuando no existe
			io.WriteString(w, `{"id":null}`)
		case r.Method == "DELETE" && r.URL.Path == "/api/v4/admin/item/table/qos_net/gone":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "tok", false)

	q, err := c.GetQoSNet("q1")
	if err != nil {
		t.Fatal(err)
	}
	if q.Name != "Q1" || q.Bandwidth["average_download"] != float64(100) {
		t.Fatalf("qos = %#v", q)
	}

	if _, err := c.GetQoSNet("noexiste"); !IsNotFound(err) {
		t.Fatalf("quería IsNotFound, error = %v", err)
	}
	if _, err := c.GetNetworkInterface("noexiste"); !IsNotFound(err) {
		t.Fatalf("quería IsNotFound, error = %v", err)
	}

	if err := c.DeleteQoSNet("gone"); err != nil {
		t.Fatalf("borrar algo que ya no existe no debería fallar: %v", err)
	}
	if err := c.UpdateQoSNet("q1", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

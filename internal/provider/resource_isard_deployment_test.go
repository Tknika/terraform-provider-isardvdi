package provider

import (
	"strings"
	"testing"
)

func TestWireguardRequiredDetail(t *testing.T) {
	got := wireguardRequiredDetail([]string{"default"})
	if !strings.Contains(got, `network_interfaces = ["default", "wireguard"]`) {
		t.Fatalf("el mensaje no sugiere la línea corregida:\n%s", got)
	}

	// Lista vacía: la sugerencia es solo wireguard
	if got := wireguardRequiredDetail(nil); !strings.Contains(got, `network_interfaces = ["wireguard"]`) {
		t.Fatalf("sugerencia incorrecta con lista vacía:\n%s", got)
	}
}

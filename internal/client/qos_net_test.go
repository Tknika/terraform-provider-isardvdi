package client

import (
	"reflect"
	"testing"
)

func TestBandwidthRoundTrip(t *testing.T) {
	flat := map[string]interface{}{
		"average_download": float64(10240),
		"peak_download":    float64(20480),
		"burst_download":   float64(102400),
		"average_upload":   float64(5120),
		"peak_upload":      float64(10240),
		"burst_upload":     float64(51200),
	}

	isard := toIsardBandwidth(flat)
	want := map[string]interface{}{
		"inbound":  map[string]interface{}{"@average": float64(10240), "@peak": float64(20480), "@burst": float64(102400)},
		"outbound": map[string]interface{}{"@average": float64(5120), "@peak": float64(10240), "@burst": float64(51200)},
	}
	if !reflect.DeepEqual(isard, want) {
		t.Fatalf("toIsardBandwidth = %#v\nquería %#v", isard, want)
	}

	if back := fromIsardBandwidth(isard); !reflect.DeepEqual(back, flat) {
		t.Fatalf("fromIsardBandwidth = %#v\nquería %#v", back, flat)
	}
}

func TestBandwidthPartialAndExtraKeys(t *testing.T) {
	// Solo subida: no debe aparecer "inbound"
	isard := toIsardBandwidth(map[string]interface{}{"average_upload": int64(100)})
	if _, ok := isard["inbound"]; ok {
		t.Fatalf("no debería enviar inbound: %#v", isard)
	}

	// Lo que devuelve Isard puede traer claves que el provider no gestiona (@floor)
	api := map[string]interface{}{
		"inbound": map[string]interface{}{"@average": float64(125), "@floor": float64(0)},
	}
	got := fromIsardBandwidth(api)
	if len(got) != 1 || got["average_download"] != float64(125) {
		t.Fatalf("fromIsardBandwidth = %#v", got)
	}

	if got := fromIsardBandwidth(nil); len(got) != 0 {
		t.Fatalf("bandwidth vacío debería dar mapa vacío: %#v", got)
	}
}

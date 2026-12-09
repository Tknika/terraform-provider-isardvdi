package client

import (
	"encoding/json"
	"testing"
)

func TestMetadataIDFromUUID(t *testing.T) {
	// Valor calculado con la función de Isard:
	// uuid.UUID(id).int & 0xFFFFFFFFFFFFFFFF
	got, err := metadataIDFromUUID("b9a9f934-f57b-4129-e601-c38b194ac3b8")
	if err != nil {
		t.Fatal(err)
	}
	if want := uint64(16573743105892336568); got != want {
		t.Fatalf("metadata_id = %d, quería %d", got, want)
	}

	if _, err := metadataIDFromUUID("no-es-un-uuid"); err == nil {
		t.Fatal("un id que no es UUID debería dar error")
	}
}

func TestFormatMetadataID(t *testing.T) {
	cases := map[string]string{
		"1.3229737700044106e+19": "13229737700044105728",
		"16573743105892336568":   "16573743105892336568",
		"42":                     "42",
	}
	for in, want := range cases {
		if got := formatMetadataID(json.Number(in)); got != want {
			t.Errorf("formatMetadataID(%s) = %s, quería %s", in, got, want)
		}
	}
}

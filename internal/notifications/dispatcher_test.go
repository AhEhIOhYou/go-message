package notifications

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMessagePayload(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"text", "test text!", "test text!"},
		{"attachment", "", "Вложение"},
		{"long unicode", strings.Repeat("😀", 250), strings.Repeat("😀", 240) + "…"},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := messagePayload("chat", "message", test.body)
			if err != nil {
				t.Fatal(err)
			}
			var payload struct {
				Body string `json:"body"`
				Tag  string `json:"tag"`
			}
			if err := json.Unmarshal(raw, &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Body != test.want || payload.Tag != "message:message" {
				t.Fatalf("unexpected payload: %+v", payload)
			}
		})
	}
}

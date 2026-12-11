package controller

import (
	"strings"
	"testing"
)

func TestExtractPelicanSVG(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		wantOK bool
	}{
		{
			name:   "plain svg",
			input:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><circle cx="10" cy="10" r="4"/></svg>`,
			wantOK: true,
		},
		{
			name:   "wrapped in markdown fence and text",
			input:  "Here you go:\n```svg\n<svg viewBox=\"0 0 400 300\"><rect width=\"10\" height=\"10\"/></svg>\n```",
			wantOK: true,
		},
		{
			name:   "script rejected",
			input:  `<svg viewBox="0 0 400 300"><script>alert(1)</script><circle r="4"/></svg>`,
			wantOK: false,
		},
		{
			name:   "event handler rejected",
			input:  `<svg viewBox="0 0 400 300"><rect width="10" height="10" onload="alert(1)"/></svg>`,
			wantOK: false,
		},
		{
			name:   "external href rejected",
			input:  `<svg viewBox="0 0 400 300"><image href="https://example.com/a.png"/></svg>`,
			wantOK: false,
		},
		{
			name:   "javascript href rejected",
			input:  `<svg viewBox="0 0 400 300"><a href="javascript:alert(1)"><text>x</text></a></svg>`,
			wantOK: false,
		},
		{
			name:   "foreignObject rejected",
			input:  `<svg viewBox="0 0 400 300"><foreignObject><div>x</div></foreignObject></svg>`,
			wantOK: false,
		},
		{
			name:   "no svg",
			input:  "I cannot draw that.",
			wantOK: false,
		},
		{
			name:   "truncated svg",
			input:  `<svg viewBox="0 0 400 300"><circle r="4"/>`,
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := extractPelicanSVG(tc.input)
			if ok != tc.wantOK {
				t.Fatalf("extractPelicanSVG() ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && !strings.HasPrefix(got, "<svg") {
				t.Fatalf("extracted value does not start with <svg: %q", got)
			}
		})
	}
}

func TestPelicanResponseText(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"role":"assistant","content":"<svg></svg>"}}]}`)
	if got := pelicanResponseText(body); got != "<svg></svg>" {
		t.Fatalf("string content = %q", got)
	}
	parts := []byte(`{"choices":[{"message":{"content":[{"type":"text","text":"<svg>"},{"type":"text","text":"</svg>"}]}}]}`)
	if got := pelicanResponseText(parts); got != "<svg></svg>" {
		t.Fatalf("array content = %q", got)
	}
	if got := pelicanResponseText([]byte(`not json`)); got != "" {
		t.Fatalf("invalid body = %q", got)
	}
}

func TestPelicanModelSupported(t *testing.T) {
	for _, name := range []string{"gpt-4o", "claude-sonnet-4", "gemini-2.5-pro", "deepseek-chat", "gpt-4o-mini"} {
		if !pelicanModelSupported(name) {
			t.Fatalf("%s should be supported", name)
		}
	}
	for _, name := range []string{"text-embedding-3-small", "gpt-image-1", "whisper-1", "dall-e-3", ""} {
		if pelicanModelSupported(name) {
			t.Fatalf("%s should not be supported", name)
		}
	}
}

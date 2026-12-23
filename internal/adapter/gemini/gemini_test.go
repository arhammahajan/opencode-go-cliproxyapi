package gemini

import (
	"strings"
	"testing"
)

func TestURL(t *testing.T) {
	if got := URL("https://h/v1beta/", "gemini-4-argon", false); got != "https://h/v1beta/models/gemini-4-argon:generateContent" {
		t.Fatal(got)
	}
	if got := URL("https://h/v1beta", "a/b?c", true); got != "https://h/v1beta/models/a%2Fb%3Fc:streamGenerateContent?alt=sse" {
		t.Fatal(got)
	}
}

func TestStreamAnySplit(t *testing.T) {
	stream := "data: {\"a\":\"x y\"}\r\n\r\n: ping\n\ndata: {\ndata: \"b\": 2}\n\ndata: {\"c\":3}"
	for size := 1; size <= len(stream); size++ {
		c := NewStreamConverter()
		var got []string
		for rest := stream; rest != ""; {
			n := min(size, len(rest))
			events, done, err := c.Feed([]byte(rest[:n]))
			if err != nil || done {
				t.Fatalf("size %d: done=%v err=%v", size, done, err)
			}
			for _, e := range events {
				got = append(got, string(e))
			}
			rest = rest[n:]
		}
		for _, e := range c.Flush() {
			got = append(got, string(e))
		}
		if s := strings.Join(got, "|"); s != `{"a":"x y"}|{"b":2}|{"c":3}` {
			t.Fatalf("size %d: %s", size, s)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, chunk := range []string{"data: {bad\n\n", "data: {\"error\":{\"code\":503,\"message\":\"busy\"}}\n\n"} {
		if _, _, err := NewStreamConverter().Feed([]byte(chunk)); err == nil {
			t.Fatalf("accepted %q", chunk)
		}
	}
	if _, err := ConvertNonStreamResponse(200, []byte("<html>")); err == nil {
		t.Fatal("accepted HTML")
	}
	if _, err := ConvertNonStreamResponse(429, []byte(`{"error":{"message":"slow down"}}`)); err == nil {
		t.Fatal("accepted 429")
	}
}

func TestInitialUserContent(t *testing.T) {
	got, err := InitialUserContent([]byte(`{"contents":[{"role":"model","parts":[{"text":"no"}]},{"parts":[{"text":"hi"},{"inlineData":{"data":"QQ"}}]},{"role":"model","parts":[{"text":"x"}]},{"role":"user","parts":[{"text":"later"}]}]}`))
	if err != nil || got != "hiQQ" {
		t.Fatalf("%q %v", got, err)
	}
}

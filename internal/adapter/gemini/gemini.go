// Package gemini forwards Gemini generateContent requests to OpenCode Go's
// Gemini endpoint. Bodies pass through unchanged; only the stream framing
// differs, because the host adds its own SSE framing to each JSON chunk.
package gemini

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"opencode-go-cliproxyapi/internal/adapter/shared"
	"opencode-go-cliproxyapi/internal/errclass"
)

// Format is CLIProxyAPI's name for the Gemini client format.
const Format = "gemini"

// URL returns the generation endpoint for one upstream model.
func URL(baseURL, model string, stream bool) string {
	u := strings.TrimRight(baseURL, "/") + "/models/" + url.PathEscape(model)
	if stream {
		return u + ":streamGenerateContent?alt=sse"
	}
	return u + ":generateContent"
}

// ConvertNonStreamResponse returns the upstream response unchanged once it is
// known to be a JSON object.
func ConvertNonStreamResponse(status int, body []byte) ([]byte, *errclass.Error) {
	if status >= 400 {
		return nil, shared.UpstreamStatusError(status, body)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(body, &object) != nil || object == nil {
		return nil, errclass.Translation("malformed Gemini response JSON")
	}
	return body, nil
}

// StreamConverter turns the upstream SSE stream into bare JSON chunks. Gemini
// streams have no end marker: they are done when the upstream closes.
type StreamConverter struct{ framer *shared.SSEFramer }

func NewStreamConverter() *StreamConverter {
	return &StreamConverter{framer: shared.NewSSEFramer(false)}
}

func (c *StreamConverter) Feed(chunk []byte) (events [][]byte, done bool, eErr *errclass.Error) {
	c.framer.Push(chunk)
	for {
		_, data, _, ok := c.framer.Next()
		if !ok {
			return events, false, nil
		}
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			return events, true, nil
		}
		var top struct {
			Error *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		var compact bytes.Buffer
		if json.Unmarshal([]byte(data), &top) != nil || json.Compact(&compact, []byte(data)) != nil {
			return events, false, errclass.Translation("malformed Gemini stream chunk")
		}
		if top.Error != nil {
			return events, false, shared.UpstreamStatusError(max(top.Error.Code, 500), []byte(top.Error.Message))
		}
		events = append(events, compact.Bytes())
	}
}

// Flush returns a final chunk the upstream sent without a closing blank line.
func (c *StreamConverter) Flush() [][]byte {
	events, _, _ := c.Feed([]byte("\n\n"))
	return events
}

// InitialUserContent returns the content of the first user turn, which
// identifies a conversation that carries no session ID.
func InitialUserContent(body []byte) (string, *errclass.Error) {
	type blob struct {
		Data string `json:"data"`
	}
	var req struct {
		Contents []struct {
			Role  string `json:"role"`
			Parts []struct {
				Text        string `json:"text"`
				InlineData  *blob  `json:"inlineData"`
				InlineData2 *blob  `json:"inline_data"`
			} `json:"parts"`
		} `json:"contents"`
	}
	if json.Unmarshal(body, &req) != nil {
		return "", errclass.Translation("malformed gemini request JSON")
	}
	var out strings.Builder
	started := false
	for _, content := range req.Contents {
		user := content.Role == "user" || content.Role == ""
		if !user {
			if started {
				break
			}
			continue
		}
		started = true
		for _, part := range content.Parts {
			out.WriteString(part.Text)
			for _, b := range []*blob{part.InlineData, part.InlineData2} {
				if b != nil {
					out.WriteString(b.Data)
				}
			}
		}
	}
	return out.String(), nil
}

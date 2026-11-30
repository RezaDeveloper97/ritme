package ai

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ritme/backend-go/internal/platform/pdfimage"
)

// OpenAICompat is a provider that speaks the OpenAI chat-completions API: POST {base}/chat/completions, with
// server-sent events when streaming. The ArvanCloud AI gateway (docs.arvancloud.ir/fa/aiaas/gateway) is one: its
// address ends in /v1, the key travels as `Authorization: apikey <key>`, and the `model` field picks one of the
// models attached to the gateway — so one adapter serves every model the catalogue lists for it (route.go).
//
// It implements Chatter (streaming, photos as data: URLs), LogParser, Scripter and Extractor (images; a PDF is
// rendered to one image per page first, see extractPDF), and Transcriber over the
// OpenAI audio API (POST {base}/audio/transcriptions, multipart) for the speech models attached to the gateway.
//
// Like Gemini: the key is only ever in the Authorization header, error bodies are never read into errors (they
// could echo the request) and nothing of the payload is logged.
type OpenAICompat struct {
	provider string
	baseURL  string
	auth     string // the whole Authorization header value
	model    string // default model when the call carries no route (tests)
	http     *http.Client
	// extractHTTP serves extraction calls when set (WithExtractHTTPClient); nil = http.
	extractHTTP *http.Client
	callTimeout time.Duration
	streamIdle  time.Duration
}

// OpenAICompatConfig configures an OpenAI-compatible provider.
type OpenAICompatConfig struct {
	Provider string // the provider id recorded in the usage log (ProviderArvan)
	BaseURL  string // ends in /v1
	APIKey   string
	// AuthScheme is the word before the key in the Authorization header ("Bearer" when empty; "apikey" for Arvan).
	AuthScheme string
	// Model is used only when a call carries no route.
	Model string
}

// PDF extraction on a provider that reads images only.
const (
	// MaxPDFPages is how many pages of a PDF are rendered and read (the rest is ignored).
	MaxPDFPages = 10
	// pdfPageCalls is how many pages of one PDF are read at the same time.
	pdfPageCalls = 3
)

// Output caps of the non-chat calls (the same bounds as Gemini's).
const (
	openAIParseMaxTokens   = GeminiParseMaxOutputTokens
	openAIExtractMaxTokens = GeminiExtractMaxOutputTokens
)

// NewOpenAICompat builds the provider.
func NewOpenAICompat(cfg OpenAICompatConfig, client *http.Client) *OpenAICompat {
	scheme := cfg.AuthScheme
	if scheme == "" {
		scheme = "Bearer"
	}
	return &OpenAICompat{provider: cfg.Provider, baseURL: strings.TrimRight(cfg.BaseURL, "/"), auth: scheme + " " + cfg.APIKey,
		model: cfg.Model, http: client, callTimeout: DefaultCallTimeout, streamIdle: GeminiStreamIdleTimeout}
}

// WithCallTimeout sets the bound of one non-streaming call (≤ 0 keeps the current one).
func (o *OpenAICompat) WithCallTimeout(d time.Duration) *OpenAICompat {
	if d > 0 {
		o.callTimeout = d
	}
	return o
}

// WithStreamIdleTimeout sets the longest silence between two lines of a stream (≤ 0 keeps the current one).
func (o *OpenAICompat) WithStreamIdleTimeout(d time.Duration) *OpenAICompat {
	if d > 0 {
		o.streamIdle = d
	}
	return o
}

type oaPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *oaImageURL `json:"image_url,omitempty"`
}

type oaImageURL struct {
	URL string `json:"url"`
}

// oaMessage is one message: Content is a string, or parts when the turn carries images.
type oaMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type oaRequest struct {
	Model         string         `json:"model"`
	Messages      []oaMessage    `json:"messages"`
	MaxTokens     int            `json:"max_tokens,omitempty"`
	Temperature   float64        `json:"temperature"`
	Stream        bool           `json:"stream,omitempty"`
	StreamOptions map[string]any `json:"stream_options,omitempty"`
}

type oaUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

func (m *oaUsage) apply(u *Usage) {
	if m == nil || (m.PromptTokens == 0 && m.CompletionTokens == 0) {
		return
	}
	u.InputTokens, u.OutputTokens = m.PromptTokens, m.CompletionTokens
}

type oaResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *oaUsage `json:"usage"`
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func (o *OpenAICompat) usage(ctx context.Context) Usage {
	return Usage{Provider: o.provider, Model: routeModel(ctx, o.model)}
}

func (o *OpenAICompat) request(ctx context.Context, body oaRequest) (*http.Request, []byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: encode request", ErrUpstream)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		clear(raw)
		return nil, nil, fmt.Errorf("%w: build request", ErrUpstream)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", o.auth)
	return req, raw, nil
}

// complete runs one non-streaming completion and returns the answer text.
func (o *OpenAICompat) complete(ctx context.Context, body oaRequest) (string, Usage, error) {
	return o.completeWithin(ctx, body, o.callTimeout, o.http)
}

// WithExtractHTTPClient sets the HTTP client of extraction calls: one whose wait for the response headers is as
// long as ExtractCallTimeout (the ordinary client gives up after the short calls' bound).
func (o *OpenAICompat) WithExtractHTTPClient(c *http.Client) *OpenAICompat {
	o.extractHTTP = c
	return o
}

// completeWithin is complete with its own bound and client (extraction: extractTimeout, the extraction client).
func (o *OpenAICompat) completeWithin(ctx context.Context, body oaRequest, timeout time.Duration, client *http.Client) (string, Usage, error) {
	u := o.usage(ctx)
	body.Model = u.Model
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, raw, err := o.request(ctx, body)
	if err != nil {
		return "", u, err
	}
	start := time.Now()
	res, err := client.Do(req)
	clear(raw)
	u.Latency = time.Since(start)
	if err != nil {
		return "", u, fmt.Errorf("%w: request failed", ErrUpstream)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxGeminiResponse))
	if err != nil {
		return "", u, fmt.Errorf("%w: read response", ErrUpstream)
	}
	if res.StatusCode != http.StatusOK {
		return "", u, fmt.Errorf("%w: status %d", ErrUpstream, res.StatusCode)
	}
	var out oaResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", u, fmt.Errorf("%w: decode response", ErrUpstream)
	}
	out.Usage.apply(&u)
	if len(out.Choices) == 0 {
		return "", u, fmt.Errorf("%w: no choices", ErrUpstream)
	}
	if out.Choices[0].FinishReason == "content_filter" {
		return "", u, fmt.Errorf("%w: blocked", ErrUpstream)
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), u, nil
}

// ParseLog implements LogParser.
func (o *OpenAICompat) ParseLog(ctx context.Context, req LogParseRequest) ([]Candidate, Usage, error) {
	text, u, err := o.complete(ctx, oaRequest{MaxTokens: openAIParseMaxTokens, Messages: []oaMessage{
		{Role: "system", Content: geminiParseInstruction},
		{Role: "user", Content: parseLogPrompt(req)},
	}})
	if err != nil {
		return nil, u, err
	}
	out, err := decodeCandidates(text)
	return out, u, err
}

// PilotScript implements Scripter.
func (o *OpenAICompat) PilotScript(ctx context.Context, req PilotRequest) (string, Usage, error) {
	text, u, err := o.complete(ctx, oaRequest{MaxTokens: PilotMaxOutputTokens, Messages: []oaMessage{
		{Role: "system", Content: pilotInstruction},
		{Role: "user", Content: pilotPrompt(req)},
	}})
	if err != nil {
		return "", u, err
	}
	return stripJSONFence(text), u, nil
}

// audioFileName is the upload's file name: speech endpoints pick the decoder from the extension.
func audioFileName(mime string) string {
	switch mime {
	case "audio/webm":
		return "audio.webm"
	case "audio/ogg":
		return "audio.ogg"
	case "audio/mp4":
		return "audio.m4a"
	case "audio/wav":
		return "audio.wav"
	case "audio/mpeg":
		return "audio.mp3"
	}
	return "audio"
}

// Transcribe implements Transcriber over POST {base}/audio/transcriptions (multipart: model, language, file). The
// one copy of the recording this makes — the multipart body — is zeroed as soon as the request is done. The audio
// size is always recorded (Usage.AudioBytes, set by the Client); token counts when the model reports them.
func (o *OpenAICompat) Transcribe(ctx context.Context, req TranscribeRequest) (Transcript, Usage, error) {
	u := o.usage(ctx)
	if o.callTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.callTimeout)
		defer cancel()
	}
	var buf bytes.Buffer
	// Sized for the whole body up front: a buffer that grows would leave an unwiped partial copy of the audio behind.
	buf.Grow(len(req.Audio.Data) + len(u.Model) + len(req.Language) + 2048)
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("model", u.Model)
	if req.Language != "" {
		_ = w.WriteField("language", req.Language)
	}
	_ = w.WriteField("response_format", "json")
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+audioFileName(req.Audio.MIME)+`"`)
	h.Set("Content-Type", req.Audio.MIME)
	part, err := w.CreatePart(h)
	if err == nil {
		_, err = part.Write(req.Audio.Data)
	}
	if err == nil {
		err = w.Close()
	}
	raw := buf.Bytes()
	defer func() { clear(raw[:cap(raw)]) }()
	if err != nil {
		return Transcript{}, u, fmt.Errorf("%w: encode request", ErrUpstream)
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/audio/transcriptions", bytes.NewReader(raw))
	if err != nil {
		return Transcript{}, u, fmt.Errorf("%w: build request", ErrUpstream)
	}
	hreq.Header.Set("Content-Type", w.FormDataContentType())
	hreq.Header.Set("Authorization", o.auth)
	start := time.Now()
	res, err := o.http.Do(hreq)
	u.Latency = time.Since(start)
	if err != nil {
		return Transcript{}, u, fmt.Errorf("%w: request failed", ErrUpstream)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxGeminiResponse))
	if err != nil {
		return Transcript{}, u, fmt.Errorf("%w: read response", ErrUpstream)
	}
	if res.StatusCode != http.StatusOK {
		return Transcript{}, u, fmt.Errorf("%w: status %d", ErrUpstream, res.StatusCode)
	}
	// Token-billed speech models (gpt-4o-transcribe) report usage as input_tokens / output_tokens with the audio
	// share in input_token_details; duration-billed ones (whisper) report none.
	var out struct {
		Text  string `json:"text"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			Details      struct {
				AudioTokens int `json:"audio_tokens"`
			} `json:"input_token_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return Transcript{}, u, fmt.Errorf("%w: decode response", ErrUpstream)
	}
	if out.Usage != nil {
		u.InputTokens, u.OutputTokens, u.AudioTokens = out.Usage.InputTokens, out.Usage.OutputTokens, out.Usage.Details.AudioTokens
	}
	return Transcript{Text: strings.TrimSpace(out.Text), Language: req.Language}, u, nil
}

// Extract implements Extractor. An image travels as an image part; a PDF cannot, so its pages are rendered to
// images first (extractPDF) and read one by one.
func (o *OpenAICompat) Extract(ctx context.Context, req ExtractRequest) (Extraction, Usage, error) {
	switch {
	case req.Document.MIME == "application/pdf":
		return o.extractPDF(ctx, req)
	case !strings.HasPrefix(req.Document.MIME, "image/"):
		return Extraction{}, o.usage(ctx), fmt.Errorf("%w: document type not supported by this provider", ErrUpstream)
	}
	return o.extractImage(ctx, req, req.Document.MIME, req.Document.Data)
}

// extractImage reads one image with the request's schema.
func (o *OpenAICompat) extractImage(ctx context.Context, req ExtractRequest, mime string, data []byte) (Extraction, Usage, error) {
	text, u, err := o.completeWithin(ctx, oaRequest{MaxTokens: openAIExtractMaxTokens, Messages: []oaMessage{
		{Role: "system", Content: geminiExtractInstruction},
		{Role: "user", Content: []oaPart{
			{Type: "text", Text: extractPrompt(req)},
			{Type: "image_url", ImageURL: &oaImageURL{URL: dataURL(mime, data)}},
		}},
	}}, extractTimeout(o.callTimeout), cmp.Or(o.extractHTTP, o.http))
	if err != nil {
		return Extraction{}, u, err
	}
	out, err := decodeExtraction(text)
	return out, u, err
}

// extractPDF renders the first MaxPDFPages pages of the PDF (internal/platform/pdfimage: poppler, nothing on disk)
// and reads them pdfPageCalls at a time; the answers are merged in page order (first answer per field, every item
// row) and the usage is the sum. One page failing fails the call: the caller retries the document. Without the
// renderer the PDF is refused with ErrUpstream (a fallback model that reads PDFs may take the call); a PDF that
// cannot be opened is ErrInvalidRequest.
func (o *OpenAICompat) extractPDF(ctx context.Context, req ExtractRequest) (Extraction, Usage, error) {
	total := o.usage(ctx)
	start := time.Now()
	pages, err := pdfimage.Pages(ctx, req.Document.Data, MaxPDFPages)
	switch {
	case errors.Is(err, pdfimage.ErrUnreadable):
		return Extraction{}, total, fmt.Errorf("%w: unreadable pdf", ErrInvalidRequest)
	case err != nil:
		return Extraction{}, total, fmt.Errorf("%w: pdf pages could not be rendered", ErrUpstream)
	}
	defer pdfimage.Wipe(pages)
	var (
		mu    sync.Mutex
		parts = make([]Extraction, len(pages))
	)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(pdfPageCalls)
	for i, page := range pages {
		g.Go(func() error {
			ex, u, err := o.extractImage(gctx, req, pdfimage.MIME, page)
			mu.Lock()
			total.InputTokens += u.InputTokens
			total.OutputTokens += u.OutputTokens
			parts[i] = ex
			mu.Unlock()
			return err
		})
	}
	err = g.Wait()
	total.Latency = time.Since(start)
	if err != nil {
		return Extraction{}, total, err
	}
	out := Extraction{}
	seen := map[string]bool{}
	for _, p := range parts {
		for _, f := range p.Fields {
			if !seen[f.Key] {
				seen[f.Key] = true
				out.Fields = append(out.Fields, f)
			}
		}
		out.Items = append(out.Items, p.Items...)
	}
	return out, total, nil
}

func oaFinish(reason string) string {
	switch strings.ToLower(reason) {
	case "":
		return ""
	case "stop":
		return FinishStop
	case "length":
		return FinishLength
	default: // content_filter, …
		return FinishSafety
	}
}

// ChatStream implements Chatter over a streamed completion. ctx bounds the whole stream (Client.Chat owns it); a
// silence longer than streamIdle abandons it. Usage arrives in the last chunk (stream_options.include_usage);
// when a gateway does not send it, the Client records its own estimate.
func (o *OpenAICompat) ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatChunk, error) {
	u := o.usage(ctx)
	body := oaRequest{Model: u.Model, MaxTokens: req.MaxOutputTokens, Temperature: 0.4, Stream: true,
		StreamOptions: map[string]any{"include_usage": true},
		Messages:      []oaMessage{{Role: "system", Content: req.System + fmt.Sprintf(geminiChatSuffix, req.Language)}}}
	for _, m := range req.Messages {
		role := "user"
		if m.Role == RoleAssistant {
			role = "assistant"
		}
		if len(m.Images) == 0 {
			text := m.Text
			if text == "" {
				text = " "
			}
			body.Messages = append(body.Messages, oaMessage{Role: role, Content: text})
			continue
		}
		parts := make([]oaPart, 0, 1+len(m.Images))
		if m.Text != "" {
			parts = append(parts, oaPart{Type: "text", Text: m.Text})
		}
		for _, img := range m.Images {
			parts = append(parts, oaPart{Type: "image_url", ImageURL: &oaImageURL{URL: dataURL(img.MIME, img.Data)}})
		}
		body.Messages = append(body.Messages, oaMessage{Role: role, Content: parts})
	}
	sctx, scancel := context.WithCancel(ctx)
	hreq, raw, err := o.request(sctx, body)
	if err != nil {
		scancel()
		return nil, err
	}
	hreq.Header.Set("Accept", "text/event-stream")
	start := time.Now()
	res, err := o.http.Do(hreq) //nolint:bodyclose // closed by the stream goroutine below (or right away on a non-200)
	clear(raw)
	if err != nil {
		scancel()
		return nil, fmt.Errorf("%w: request failed", ErrUpstream)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		scancel()
		return nil, fmt.Errorf("%w: status %d", ErrUpstream, res.StatusCode)
	}
	idle := o.streamIdle
	idleTimer := time.AfterFunc(idle, scancel)
	out := make(chan ChatChunk)
	go func() {
		defer close(out)
		defer scancel()
		defer idleTimer.Stop()
		defer func() { _ = res.Body.Close() }()
		emit := func(c ChatChunk) bool {
			select {
			case out <- c:
				return true
			case <-ctx.Done():
				return false
			}
		}
		fail := func(msg string) {
			u.Latency = time.Since(start)
			emit(ChatChunk{Err: fmt.Errorf("%w: %s", ErrUpstream, msg), Usage: u})
		}
		sc := bufio.NewScanner(io.LimitReader(res.Body, maxGeminiStream))
		sc.Buffer(make([]byte, 0, 64<<10), maxGeminiLine)
		finish, gotText := "", false
		for sc.Scan() {
			idleTimer.Reset(idle)
			line := sc.Bytes()
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			payload := bytes.TrimSpace(line[len("data:"):])
			if bytes.Equal(payload, []byte("[DONE]")) {
				break
			}
			var chunk oaResponse
			if err := json.Unmarshal(payload, &chunk); err != nil {
				fail("decode stream")
				return
			}
			chunk.Usage.apply(&u)
			if len(chunk.Choices) == 0 {
				continue
			}
			c := chunk.Choices[0]
			if c.Delta.Content != "" {
				gotText = true
				if !emit(ChatChunk{Delta: c.Delta.Content, Usage: u}) {
					return
				}
			}
			if f := oaFinish(c.FinishReason); f != "" {
				finish = f
			}
		}
		if err := sc.Err(); err != nil {
			if ctx.Err() != nil {
				return // the consumer cancelled or the stream's time ran out: nobody is reading
			}
			if sctx.Err() != nil {
				fail("stream idle")
				return
			}
			fail("read stream")
			return
		}
		if finish == "" {
			if !gotText {
				fail("empty stream")
				return
			}
			finish = FinishStop
		}
		u.Latency = time.Since(start)
		emit(ChatChunk{Done: true, Finish: finish, Usage: u})
	}()
	return out, nil
}

// ListModels asks the gateway which models it serves (GET {base}/models), sorted. Used by the admin «همگام‌سازی»
// of the catalogue; a gateway without the endpoint answers ErrUpstream and the admin adds models by hand.
func (o *OpenAICompat) ListModels(ctx context.Context) ([]string, error) {
	if o.callTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.callTimeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.baseURL+"/models", http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("%w: build request", ErrUpstream)
	}
	req.Header.Set("Authorization", o.auth)
	res, err := o.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: request failed", ErrUpstream)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUpstream, res.StatusCode)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxGeminiResponse)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: decode response", ErrUpstream)
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

package assistant

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/ai"
)

// scriptChat streams deltas, then Done (done set) or — like a slow provider — waits for the context to end and
// closes without Done.
type scriptChat struct {
	deltas []string
	done   bool
	finish string
}

func (s scriptChat) ChatStream(ctx context.Context, _ ai.ChatRequest) (<-chan ai.ChatChunk, error) {
	ch := make(chan ai.ChatChunk)
	go func() {
		defer close(ch)
		for _, d := range s.deltas {
			select {
			case ch <- ai.ChatChunk{Delta: d}:
			case <-ctx.Done():
				return
			}
		}
		if !s.done {
			<-ctx.Done() // still writing when the timeout cuts the stream
			return
		}
		select {
		case ch <- ai.ChatChunk{Done: true, Finish: s.finish}:
		case <-ctx.Done():
		}
	}()
	return ch, nil
}

func chatClient(s scriptChat) *ai.Client {
	return ai.NewClientWith(ai.Options{Provider: "spy", Chatter: s})
}

var summaryReq = ai.ChatRequest{Messages: []ai.ChatMessage{{Role: ai.RoleUser, Text: "summarise"}}, Language: "en"}

// BE06-1: a summary cut off by the timeout is not a summary.
func TestCollect_TimeoutIsNoSummary(t *testing.T) {
	got, err := collectWithin(context.Background(), chatClient(scriptChat{deltas: []string{"Half a ", "summ"}}), summaryReq, 50*time.Millisecond)
	require.ErrorIs(t, err, ErrNoSummary, "a stream closed without Done must not be saved")
	assert.Empty(t, got)

	got, err = collectWithin(context.Background(), chatClient(scriptChat{deltas: []string{"Whole ", "summary."}, done: true, finish: ai.FinishStop}),
		summaryReq, 5*time.Second)
	require.NoError(t, err)
	assert.Equal(t, "Whole summary.", got)

	_, err = collectWithin(context.Background(), chatClient(scriptChat{deltas: []string{"x"}, done: true, finish: ai.FinishSafety}), summaryReq, 5*time.Second)
	assert.ErrorIs(t, err, ErrNoSummary, "a blocked summary")
}

// BE06-11: a playground answer that closed without Done is partial ("timeout"), not complete.
func TestPlaygroundEnd(t *testing.T) {
	partial, finish := playgroundEnd(nil, false, "")
	assert.True(t, partial)
	assert.Equal(t, "timeout", finish)
	partial, finish = playgroundEnd(errors.New("upstream"), false, "")
	assert.True(t, partial)
	assert.Equal(t, "error", finish)
	partial, finish = playgroundEnd(nil, true, ai.FinishLength)
	assert.False(t, partial)
	assert.Equal(t, ai.FinishLength, finish)
}

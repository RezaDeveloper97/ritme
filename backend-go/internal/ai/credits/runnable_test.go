package credits

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/ai"
	"github.com/ritme/backend-go/internal/ai/credits/store"
)

// BE06-10: voice logging can run only when its speech-to-text slot (voice_stt) can too.
func TestRunnable_NeedsTheInternalSlots(t *testing.T) {
	model := []store.AiModel{{ID: 1, IsActive: true}}
	slots := func(stt Feature) map[ai.Feature]Feature {
		return map[ai.Feature]Feature{
			ai.FeatureVoiceLog:  {Key: ai.FeatureVoiceLog, Active: true, Models: model},
			ai.FeatureAssistant: {Key: ai.FeatureAssistant, Active: true, Models: model},
			ai.FeatureVoiceSTT:  stt,
		}
	}
	ok := Feature{Key: ai.FeatureVoiceSTT, Active: true, Models: model}
	assert.True(t, runnable(slots(ok), ai.FeatureVoiceLog, true))

	off := ok
	off.Active = false
	assert.False(t, runnable(slots(off), ai.FeatureVoiceLog, true), "voice_stt switched off")
	assert.False(t, runnable(slots(off), ai.FeatureVoiceLog, false), "switched off even with the fake")
	noModel := ok
	noModel.Models = nil
	assert.False(t, runnable(slots(noModel), ai.FeatureVoiceLog, true), "voice_stt without a model")
	assert.True(t, runnable(slots(noModel), ai.FeatureVoiceLog, false), "the fake answers for a model-less slot")
	missing := slots(ok)
	delete(missing, ai.FeatureVoiceSTT)
	assert.False(t, runnable(missing, ai.FeatureVoiceLog, true), "no voice_stt row")

	assert.True(t, runnable(slots(off), ai.FeatureAssistant, true), "other features do not depend on voice_stt")
	assert.False(t, runnable(slots(ok), "nope", true), "a slot without a row")
}

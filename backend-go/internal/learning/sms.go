package learning

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	authsms "github.com/ritme/backend-go/internal/auth/sms"
	"github.com/ritme/backend-go/internal/notifications"
	"github.com/ritme/backend-go/internal/platform/config"
)

// Sender delivers the «دوره … برایت باز شد» SMS, one per course (LEARNING_SMS_PROVIDER, config.Learning):
//   - none: nothing is sent (Delivers false; outbox rows end as skipped/sms_disabled);
//   - fake: logs a masked number and sends nothing (default outside production, refused in production);
//   - gateway: Kavenegar verify/lookup with KAVENEGAR_TEMPLATE_COURSE_UNLOCKED (token10 = course title, token20 =
//     instructor name, token = course id), or KAVENEGAR_TEMPLATE_COURSE_UNLOCKED_NEUTRAL (token = course id only) for a
//     recipient with «متن خنثی» on; that one unset = no SMS for them (the login OTP's credentials).
type Sender interface {
	Name() string
	Delivers() bool
	SendUnlocked(ctx context.Context, mobile string, sms UnlockedSMS) error
}

// UnlockedSMS is one course's «برایت باز شد» SMS.
type UnlockedSMS struct {
	CourseID   uint64
	Title      string // course title
	Instructor string // instructor display name
	Discreet   bool   // the recipient's «متن خنثی»: the neutral template, no course title
}

// ErrSMSDisabled is returned by the none provider.
var ErrSMSDisabled = errors.New("learning: SMS disabled")

// NewSender resolves the configured provider.
func NewSender(cfg *config.Config, client *http.Client, logger *slog.Logger) (Sender, error) {
	if logger == nil {
		logger = slog.Default()
	}
	switch p := config.DefaultCompanionSMSProvider(cfg.Learning.SMSProvider, cfg.App); p {
	case config.CompanionSMSNone:
		return NoSMS{}, nil
	case config.CompanionSMSFake:
		if cfg.App.IsProduction() {
			return nil, errors.New("learning: the fake SMS provider cannot be used in production")
		}
		return NewFakeSMS(logger), nil
	case config.CompanionSMSGateway:
		if client == nil {
			client = &http.Client{Timeout: 30 * time.Second}
		}
		return &GatewaySMS{
			provider: authsms.NewKavenegar(cfg.SMS.Kavenegar, client, logger),
			template: cfg.Learning.UnlockTemplate, neutral: cfg.Learning.UnlockTemplateNeutral,
		}, nil
	default:
		return nil, fmt.Errorf("learning: unknown SMS provider %q", p)
	}
}

// NoSMS sends nothing.
type NoSMS struct{}

// Name implements Sender.
func (NoSMS) Name() string { return config.CompanionSMSNone }

// Delivers implements Sender.
func (NoSMS) Delivers() bool { return false }

// SendUnlocked implements Sender.
func (NoSMS) SendUnlocked(context.Context, string, UnlockedSMS) error { return ErrSMSDisabled }

// FakeSMS logs that an SMS would have gone out (masked number) and remembers what it was asked to send (tests).
type FakeSMS struct {
	logger *slog.Logger
	mu     sync.Mutex
	sent   []FakeSent
	// Fail makes the next sends fail (tests).
	Fail bool
}

// FakeSent is one SendUnlocked call the fake recorded.
type FakeSent struct {
	Mobile string
	SMS    UnlockedSMS
}

// NewFakeSMS returns the fake provider.
func NewFakeSMS(logger *slog.Logger) *FakeSMS {
	if logger == nil {
		logger = slog.Default()
	}
	return &FakeSMS{logger: logger}
}

// Name implements Sender.
func (*FakeSMS) Name() string { return config.CompanionSMSFake }

// Delivers implements Sender.
func (*FakeSMS) Delivers() bool { return true }

// SendUnlocked implements Sender. The course title is never logged.
func (f *FakeSMS) SendUnlocked(ctx context.Context, mobile string, sms UnlockedSMS) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Fail {
		return errors.New("learning: fake SMS failure")
	}
	f.logger.InfoContext(ctx, "Course unlocked SMS (fake provider, not sent)",
		slog.String("mobile", authsms.MaskMobile(mobile)), slog.Uint64("course_id", sms.CourseID), slog.Bool("discreet", sms.Discreet))
	f.sent = append(f.sent, FakeSent{Mobile: mobile, SMS: sms})
	return nil
}

// Sent returns and clears the numbers the fake was asked to reach.
func (f *FakeSMS) Sent() []string {
	var out []string
	for _, s := range f.Drain() {
		out = append(out, s.Mobile)
	}
	return out
}

// Drain returns and clears what the fake was asked to send.
func (f *FakeSMS) Drain() []FakeSent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.sent
	f.sent = nil
	return out
}

type lookup interface {
	Lookup(ctx context.Context, mobile, template string, tokens map[string]string) error
}

// GatewaySMS sends through Kavenegar verify/lookup with the course-unlocked template.
type GatewaySMS struct {
	provider lookup
	template string
	neutral  string // "" = no neutral variant registered at the gateway
}

// Name implements Sender.
func (*GatewaySMS) Name() string { return config.CompanionSMSGateway }

// Delivers implements Sender.
func (*GatewaySMS) Delivers() bool { return true }

// SendUnlocked implements Sender. A discreet recipient without a neutral template gets nothing (ErrSMSDisabled).
func (g *GatewaySMS) SendUnlocked(ctx context.Context, mobile string, sms UnlockedSMS) error {
	template, tokens, ok := UnlockedTemplate(g.template, g.neutral, sms)
	if !ok {
		return ErrSMSDisabled
	}
	return g.provider.Lookup(ctx, mobile, template, tokens)
}

// UnlockedTemplate picks the gateway template of sms and fills its tokens: the regular one names the course (token10)
// and the instructor (token20); the neutral one carries only the course id (token). ok is false when nothing may be
// sent (a discreet recipient without a neutral template, an unset template).
func UnlockedTemplate(regular, neutral string, sms UnlockedSMS) (template string, tokens map[string]string, ok bool) {
	template, ok = notifications.SMSTemplate(sms.Discreet, regular, neutral)
	if !ok || template == "" {
		return "", nil, false
	}
	tokens = map[string]string{"token": strconv.FormatUint(sms.CourseID, 10)}
	if !sms.Discreet {
		tokens["token10"] = authsms.LookupToken(sms.Title, 4)
		tokens["token20"] = authsms.LookupToken(sms.Instructor, 8)
	}
	return template, tokens, true
}

// Package config loads the service configuration from the environment.
//
// Variable names match the Laravel backend (backend/config/*.php, docker-compose.yml)
// so both stacks can be fed from the same .env during the strangler period. Go-only
// variables are HTTP_ADDR, METRICS_ADDR, STORAGE_PATH and REDIS_PREFIX; RUN_MIGRATIONS is shared (each
// service's entrypoint reads its own value).
//
// Load fails fast: every missing required variable and every malformed value is
// reported in one error, and cmd/api refuses to start.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ritme/backend-go/internal/auth/passport"
)

// DefaultCORSOrigins mirrors the fallback list in backend/config/cors.php.
var DefaultCORSOrigins = []string{
	"https://web.ritme.app",
	"http://localhost:3000",
	"http://127.0.0.1:3000",
}

// Config is the whole service configuration. It is immutable after Load.
type Config struct {
	App      App
	HTTP     HTTP
	DB       DB
	Redis    Redis
	CORS     CORS
	Passport Passport
	SMS      SMS
	Telegram Telegram
	Swagger  Swagger
	Plus     Plus
	Payment  Payment
	AI       AI
	// Companion is «همدم» (bloom B-N4-02): invite-code pepper and the invite SMS adapter.
	Companion Companion
	// Learning is the courses domain (bloom B-N8-01): the «دوره برایت باز شد» SMS adapter.
	Learning Learning
	// ReminderSMS is «یادآور پیامکی» for Ritme Plus (internal/remindersms).
	ReminderSMS ReminderSMS
	// Push is Web Push (VAPID) for reminders; empty keys = no web push (the sender does not start).
	Push Push
	// PrivateNotes is the key of the encrypted private notes (CB-LOSS-01 loss path).
	PrivateNotes PrivateNotes
	// LabFiles is the key of the encrypted lab-sheet uploads (bloom B-N6-06, internal/labs/files).
	LabFiles LabFiles
	// Files is the key of the generic encrypted file storage (CB-CORE-05, internal/files).
	Files Files
	// Media is the lesson media pipeline (bloom B-N8-02, internal/media): signed playback URL key and media root.
	Media Media
	// Sharing is the 24h doctor code pepper and the QR origin (CB-REC-03, internal/sharelinks).
	Sharing Sharing
	// Telemed is the visit booking (bloom B-N7-03, internal/telemed): hold TTL, gateway return page, Plus discount.
	Telemed Telemed
	// EngineCache is the v6 engine state cache (T-M9-31, internal/cycle/state).
	EngineCache EngineCache
	// CycleEngine (CYCLE_ENGINE = v1 | shadow | v6, default v1) picks the engine behind /cycle/today and /cycle/date
	// (T-M9-32, DECISIONS.md X-03, D-120).
	CycleEngine CycleEngine
	// StoragePath is the mounted Laravel storage/ directory (backend-storage volume):
	// Passport keys, translations, public uploads.
	StoragePath string
	// RunMigrations (RUN_MIGRATIONS, default false) makes cmd/api run db.MigrateOnStart before
	// serving. True only where goose owns the schema (stage, T-M2-28); prod keeps it false until
	// T-M2-27 — Laravel's entrypoint migrates there.
	RunMigrations bool
}

// App holds the APP_* settings.
type App struct {
	Env      string
	Debug    bool
	URL      string
	Timezone string
	Location *time.Location
}

// IsProduction reports whether APP_ENV is "production".
func (a App) IsProduction() bool { return a.Env == "production" }

// DefaultMetricsAddr is the private /metrics + /debug/pprof listener (T-M9-07): loopback only, never routed by nginx.
const DefaultMetricsAddr = "127.0.0.1:9090"

// HTTP timeout defaults (T-M9-10). DefaultHTTPWriteTimeout sits above the longest regular route: the assistant
// chat stream (90 s StreamTimeout + 10 s slack, internal/assistant). DefaultHTTPMediaTimeout covers the media
// transfer routes nginx does not buffer (instructor upload chunks, signed playback stream).
const (
	DefaultHTTPReadTimeout    = 15 * time.Second
	DefaultHTTPWriteTimeout   = 120 * time.Second
	DefaultHTTPIdleTimeout    = 60 * time.Second
	DefaultHTTPRequestTimeout = 5 * time.Second
	DefaultHTTPMediaTimeout   = time.Hour
)

// HTTP holds the listener settings.
type HTTP struct {
	Addr string
	// MetricsAddr (METRICS_ADDR, default DefaultMetricsAddr) is the second listener serving /metrics and
	// /debug/pprof/*. Set but empty means off.
	MetricsAddr string
	Timeouts    HTTPTimeouts
}

// HTTPTimeouts are the listener and per-request deadlines (T-M9-10). Each env value is a Go duration ("90s") or
// whole seconds ("90").
type HTTPTimeouts struct {
	Read  time.Duration // HTTP_READ_TIMEOUT: whole request, headers + body (default 15s)
	Write time.Duration // HTTP_WRITE_TIMEOUT: whole response (default 120s)
	Idle  time.Duration // HTTP_IDLE_TIMEOUT: keep-alive wait for the next request (default 60s)
	// Request (HTTP_REQUEST_TIMEOUT, default 5s) is the deadline of the request context, so of every DB query made
	// with it; the long-running allow-list (AI, uploads, exports) is exempt.
	Request time.Duration
	// Media (HTTP_MEDIA_TIMEOUT, default 1h) replaces Read and Write on the unbuffered media transfer routes.
	Media time.Duration
}

// WithDefaults fills the zero fields with the defaults.
func (t HTTPTimeouts) WithDefaults() HTTPTimeouts {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&t.Read, DefaultHTTPReadTimeout)
	def(&t.Write, DefaultHTTPWriteTimeout)
	def(&t.Idle, DefaultHTTPIdleTimeout)
	def(&t.Request, DefaultHTTPRequestTimeout)
	def(&t.Media, DefaultHTTPMediaTimeout)
	return t
}

// DB holds the MariaDB connection settings (DB_*).
type DB struct {
	Host     string
	Port     int
	Database string
	Username string
	Password string
	Pool     DBPool
}

// Pool defaults (T-M9-09). The Laravel stack keeps one connection per PHP-FPM worker; Go shares one pool.
const (
	DefaultDBMaxOpen         = 25
	DefaultDBConnMaxLifetime = 5 * time.Minute
	DefaultDBConnMaxIdleTime = 2 * time.Minute
)

// DBPool is the database/sql pool sizing. A zero field means its default (see WithDefaults).
type DBPool struct {
	MaxOpen         int           // DB_MAX_OPEN (default 25)
	MaxIdle         int           // DB_MAX_IDLE (default = MaxOpen, so a burst does not close and reopen connections)
	ConnMaxLifetime time.Duration // DB_CONN_MAX_LIFETIME (default 5m; a Go duration, or whole seconds)
	ConnMaxIdleTime time.Duration // DB_CONN_MAX_IDLE_TIME (default 2m; a Go duration, or whole seconds)
}

// WithDefaults fills the zero fields with the defaults.
func (p DBPool) WithDefaults() DBPool {
	if p.MaxOpen <= 0 {
		p.MaxOpen = DefaultDBMaxOpen
	}
	if p.MaxIdle <= 0 {
		p.MaxIdle = p.MaxOpen
	}
	if p.ConnMaxLifetime <= 0 {
		p.ConnMaxLifetime = DefaultDBConnMaxLifetime
	}
	if p.ConnMaxIdleTime <= 0 {
		p.ConnMaxIdleTime = DefaultDBConnMaxIdleTime
	}
	return p
}

// Redis client defaults (T-M9-10).
const (
	DefaultRedisPoolSize     = 20
	DefaultRedisDialTimeout  = 2 * time.Second
	DefaultRedisReadTimeout  = 2 * time.Second
	DefaultRedisWriteTimeout = 2 * time.Second
)

// Redis holds the Redis connection settings (REDIS_*).
type Redis struct {
	Host     string
	Port     int
	Username string
	Password string
	DB       int
	Prefix   string
	// Pool sizing and socket timeouts: REDIS_POOL_SIZE, REDIS_DIAL_TIMEOUT, REDIS_READ_TIMEOUT, REDIS_WRITE_TIMEOUT.
	// Zero means the default above. Blocking commands (BLMOVE …) get their own timeout on top of ReadTimeout from
	// go-redis.
	PoolSize     int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

// WithDefaults fills the zero pool / timeout fields with the defaults.
func (r Redis) WithDefaults() Redis {
	if r.PoolSize <= 0 {
		r.PoolSize = DefaultRedisPoolSize
	}
	if r.DialTimeout <= 0 {
		r.DialTimeout = DefaultRedisDialTimeout
	}
	if r.ReadTimeout <= 0 {
		r.ReadTimeout = DefaultRedisReadTimeout
	}
	if r.WriteTimeout <= 0 {
		r.WriteTimeout = DefaultRedisWriteTimeout
	}
	return r
}

// Addr returns host:port.
func (r Redis) Addr() string { return fmt.Sprintf("%s:%d", r.Host, r.Port) }

// CORS holds the allowed browser origins (CORS_ALLOWED_ORIGINS, comma separated).
type CORS struct {
	AllowedOrigins []string
}

// Passport holds the session-token lifetime rules (see backend/CLAUDE.MD).
type Passport struct {
	TokenLifetimeDays int
	RefreshWindowDays int
}

// Push holds VAPID_* (Web Push, internal/care reminder sender). Generate a pair with `api vapid-keys`.
type Push struct {
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	// Subject is the VAPID `sub` claim: a mailto: or https: contact of the sender.
	Subject string
	// NativePollSeconds (NATIVE_POLL_SECONDS, default 1800) is how often the Android app asks for new notifications
	// on its own channel (POST /push/native/poll answers it as next_poll_seconds). Android allows no less than 900.
	NativePollSeconds int
}

// Enabled reports whether both VAPID keys are set.
func (p Push) Enabled() bool { return p.VAPIDPublicKey != "" && p.VAPIDPrivateKey != "" }

// ReminderSMS holds the reminder-by-SMS settings (Ritme Plus: medication doses, doctor appointments, to-do tasks).
type ReminderSMS struct {
	// Provider is REMINDER_SMS_PROVIDER: none | fake | gateway (the CompanionSMS* ids). Unset = none everywhere:
	// the sender starts only when asked to. fake with APP_ENV=production is refused at start-up.
	Provider string
	// MedicationTemplate (KAVENEGAR_TEMPLATE_MED_REMINDER): tokens token10 = medication name, token = dose time.
	MedicationTemplate string
	// AppointmentTemplate (KAVENEGAR_TEMPLATE_APPOINTMENT_REMINDER): token10 = appointment title, token20 = the day
	// («فردا», «امروز», «3 روز دیگر»), token = the visit time (10:30).
	AppointmentTemplate string
	// TodoTemplate (KAVENEGAR_TEMPLATE_TODO_REMINDER): token10 = to-do task title, token = due time.
	TodoTemplate string
	// NeutralTemplate (KAVENEGAR_TEMPLATE_REMINDER_NEUTRAL): the wording without health data for users with
	// «متن خنثی» on (the default); token = the time. Empty = those users get no SMS.
	NeutralTemplate string
	// DailyCap (REMINDER_SMS_DAILY_CAP, default 8) is the most SMS one user is sent per day.
	DailyCap int
}

// SMS holds the OTP provider settings.
type SMS struct {
	Provider  string
	Kavenegar Kavenegar
	SMSIR     SMSIR
	// OTP are the per-number OTP guards (T-M12-01, S-01/S-02).
	OTP OTPLimits
}

// OTPLimits are the OTP guards (T-M12-01, T-M12-01b): send caps, the failure budget across codes and the send lock.
//
// The send caps and the failure budget count per (number, client network) — IPv4 /32, IPv6 /64, the bucket of
// ratelimit.ClientNet — so a stranger on another network cannot use them up for the owner (R-02). The *Global*
// ceilings count per number across every network: the anti-bombing / distributed-guessing backstop.
type OTPLimits struct {
	// SendShortMax codes per SendShortWindow per (number, network) (OTP_SEND_MAX_SHORT 3 / OTP_SEND_SHORT_WINDOW_MINUTES 15).
	SendShortMax    int
	SendShortWindow time.Duration
	// SendDailyMax codes per SendDailyWindow per (number, network) (OTP_SEND_MAX_DAILY 10 / OTP_SEND_DAILY_WINDOW_HOURS 24).
	SendDailyMax    int
	SendDailyWindow time.Duration
	// SendGlobalMax codes per SendDailyWindow per number, every network combined (OTP_SEND_MAX_DAILY_GLOBAL 30).
	// 0 = no global send ceiling (tests only; config validation requires >= SendDailyMax).
	SendGlobalMax int
	// FailureMax wrong codes per FailureWindow per (number, network) lock that network out of the number for LockFor
	// (OTP_FAILURE_MAX 10 / OTP_FAILURE_WINDOW_HOURS 24 / OTP_LOCK_MINUTES 60).
	FailureMax    int
	FailureWindow time.Duration
	LockFor       time.Duration
	// FailureGlobalMax wrong codes per FailureGlobalWindow per number, every network combined, lock the number on
	// every network for LockFor (OTP_FAILURE_MAX_GLOBAL 50 / OTP_FAILURE_GLOBAL_WINDOW_HOURS 24). It bounds
	// distributed guessing of the 4-digit code (D-211). 0 = no global failure ceiling (tests only).
	FailureGlobalMax    int
	FailureGlobalWindow time.Duration
	// SendLock is the per-number send lock (SET NX) around delete/insert/dispatch (OTP_SEND_LOCK_SECONDS 60).
	SendLock time.Duration
}

// Kavenegar holds KAVENEGAR_*.
type Kavenegar struct {
	APIKey           string
	Sender           string
	TemplateLoginOTP string
}

// SMSIR holds SMSIR_*.
type SMSIR struct {
	APIKey     string
	TemplateID int
	LineNumber string
}

// Telegram holds TELEGRAM_* (empty token = notifier disabled, as in prod today).
type Telegram struct {
	BotToken string
	ChatID   string
	Timeout  time.Duration
}

// Swagger holds the Basic-auth credentials guarding /docs.
type Swagger struct {
	User     string
	Password string
}

// Plus holds the Ritme Plus checkout settings (B-N2-04). Amounts are rials; the VAT rate is in basis points
// (1000 = 10 %) and is snapshotted onto every invoice at checkout.
type Plus struct {
	VATRateBps  int           // PLUS_VAT_RATE_BPS, 0–10000 (default 1000 = 10 %)
	TrialDays   int           // PLUS_TRIAL_DAYS, 1–90 (default 7)
	InvoiceTTL  time.Duration // PLUS_INVOICE_TTL_MINUTES (default 30): how long a pending checkout holds a discount
	CallbackURL string        // PLUS_CALLBACK_URL: where the gateway sends the user back (the web app's return page)
}

// Telemed holds the visit-booking settings (bloom B-N7-03). Amounts are rials.
type Telemed struct {
	HoldTTL             time.Duration // TELEMED_HOLD_MINUTES (default 10, 2–60): how long a picked slot is held for payment
	CallbackURL         string        // TELEMED_CALLBACK_URL: the web app's booking return page (default {PLUS_CALLBACK_URL origin}/services/bookings/return; always on the payment allow-list)
	PlusDiscountPercent int           // TELEMED_PLUS_DISCOUNT_PERCENT (default 20, 0–90): Plus «تخفیف ویزیت» on the visit price
	VideoProvider       string        // TELEMED_VIDEO_PROVIDER none | fake (B-N7-04): unset → fake outside production, none in production; fake refused in production
}

// Video room providers accepted by TELEMED_VIDEO_PROVIDER (internal/telemed video.go implements them).
const (
	VideoProviderNone = "none" // no provider: the video link stays empty (503 video_unavailable)
	VideoProviderFake = "fake" // a fake room URL for local / stage testing; never in production
)

// Payment provider ids accepted by PAYMENT_PROVIDER (internal/payments implements them).
const (
	PaymentProviderNone      = "none"      // no provider: checkout/verify answer 503 payment_unavailable
	PaymentProviderFake      = "fake"      // local TEST gateway (success/fail page served by Go); never in production
	PaymentProviderZarinpal  = "zarinpal"  // Zarinpal v4 REST web gateway
	PaymentProviderBazaarPay = "bazaarpay" // Café Bazaar's web payment service (the "bazaar" channel)
	PaymentProviderMyket     = "myket"     // Myket in-app billing (the "myket" channel)
)

// Payment holds the payment-gateway adapter settings (B-N2-05). No secret has a default; the merchant id lives only
// in the server's .env.
type Payment struct {
	// Provider is PAYMENT_PROVIDER: none | fake | zarinpal | bazaarpay | myket — the gateway of every client that sends no
	// payment channel. Unset → fake outside production, none in production.
	// PAYMENT_PROVIDER=fake with APP_ENV=production is refused at start-up.
	Provider string
	// CallbackBaseURL (PAYMENT_CALLBACK_BASE_URL, default APP_URL) is the public origin of this API; the gateway sends
	// the user back to {CallbackBaseURL}/api/v1/payments/{provider}/return.
	CallbackBaseURL string
	// ReturnURLs is the allow-list of web-app pages a payment may finally redirect to: PLUS_CALLBACK_URL plus
	// PAYMENT_RETURN_URLS (comma separated). Compared on scheme, host and path; anything else falls back to the first.
	ReturnURLs []string
	// Timeout (PAYMENT_HTTP_TIMEOUT_SECONDS, default 15) bounds every server-to-server gateway call.
	Timeout  time.Duration
	Zarinpal Zarinpal
	// Channels is PAYMENT_CHANNELS (comma separated channel:provider, e.g. "bazaar:bazaarpay"): the provider a store
	// build of the app must pay through. A channel that is not listed is unavailable (it never uses Provider).
	Channels  map[string]string
	BazaarPay BazaarPay
	// Bazaar / Myket are the Android store in-app billing keys (store builds of android-shell). An empty RSA key
	// leaves that store off (store verify answers 503 payment_unavailable).
	Bazaar StoreBilling
	Myket  StoreBilling
	// MyketPay is the server side of Myket in-app billing (the "myket" channel). It also uses Myket.PackageName and
	// Myket.RSAPublicKey (the purchase it posts back is signed with that key).
	MyketPay MyketPay
}

// MyketPay holds the server-side settings of Myket in-app billing (product API, verify, consume).
type MyketPay struct {
	AccessToken  string // MYKET_ACCESS_TOKEN (secret: server .env only): the developer panel's X-Access-Token; empty = channel off
	ProductTitle string // MYKET_PRODUCT_TITLE: the title of the per-amount products the provider creates in Myket
	BaseURL      string // MYKET_API_BASE_URL: override of the API origin (tests)
}

// StoreBilling holds one Android store's in-app billing settings (BAZAAR_* / MYKET_*).
type StoreBilling struct {
	PackageName  string // *_PACKAGE_NAME: the app package the purchase must name (default web.ritme.app)
	RSAPublicKey string // *_RSA_PUBLIC_KEY: base64 X.509 key from the store's developer panel (public, not a secret)
}

// BazaarPay holds BAZAARPAY_* (Café Bazaar's web payment service).
type BazaarPay struct {
	Destination string // BAZAARPAY_DESTINATION: the merchant name Bazaar issues by support ticket; empty = Bazaar's test merchant outside production, disabled in production
	Token       string // BAZAARPAY_TOKEN (secret: server .env only): "Authorization: Token …", needed for refunds
	BaseURL     string // BAZAARPAY_BASE_URL: override of the API origin (tests)
}

// Zarinpal holds ZARINPAL_* (empty merchant id = provider disabled, payments answer 503).
type Zarinpal struct {
	MerchantID string // ZARINPAL_MERCHANT_ID (secret: server .env only)
	Sandbox    bool   // ZARINPAL_SANDBOX: sandbox.zarinpal.com instead of payment.zarinpal.com
	BaseURL    string // ZARINPAL_BASE_URL: override of the gateway origin (tests); empty = from Sandbox
}

// AI provider ids accepted by AI_PROVIDER (internal/ai implements them).
const (
	AIProviderNone   = "none"   // no provider: AI features answer 503 ai_unavailable
	AIProviderFake   = "fake"   // deterministic fixtures (dev, tests, stage); never in production
	AIProviderGemini = "gemini" // Google Gemini REST (server-side key)
	// AIProviderArvan: the ArvanCloud AI gateway (OpenAI-compatible; server-side key). With gemini or arvan the
	// model of each feature comes from the admin catalogue (ai_features → ai_models, goose 00125): every adapter
	// whose key is set is available, whatever AI_PROVIDER names; the named one is only the default adapter.
	AIProviderArvan = "arvan"
)

// AI holds the AI adapter settings (B-N3-05, extended by B-N6-05). No secret has a default: the provider key lives
// only in the server's .env and is never logged.
type AI struct {
	// Provider is AI_PROVIDER: none | fake | gemini. Unset → fake outside production, none in production.
	// AI_PROVIDER=fake with APP_ENV=production is refused at start-up (it would invent health data).
	Provider string
	// Timeout (AI_HTTP_TIMEOUT_SECONDS, default 30) bounds every non-streaming provider call and the wait for the
	// response headers of a stream (a streamed chat is bounded by ai.MaxChatDuration and an idle timeout instead).
	Timeout time.Duration
	// DailyCostCapUSD (AI_DAILY_COST_CAP_USD, default 5) is the global budget of one Tehran calendar day: once the
	// estimated cost of the day's calls (ai_usage_logs) reaches it, every AI feature answers 503
	// ai_budget_exhausted until midnight. 0 refuses every call (fail closed); it is never «unlimited» (B-N6-05).
	DailyCostCapUSD float64
	// UserDailyCostCapUSD (AI_USER_DAILY_COST_CAP_USD, default 0.25) is the per-user budget of one Tehran day
	// (B-N6-05b): once one user's calls cost that much, her AI features answer 429 ai_user_budget_exhausted until
	// midnight, so one account cannot spend the global cap alone. 0 refuses every call (fail closed).
	UserDailyCostCapUSD float64
	// Prices (AI_PRICES) is the price table the cost estimate uses: comma-separated
	// `model=input/output[/audio]` in USD per 1M tokens (audio = audio input tokens; default = input). A model
	// missing from the table is priced at the table's highest rates (never free). The fake is always free.
	Prices map[string]AIPrice
	// AssistantHistoryTurns (AI_ASSISTANT_HISTORY_TURNS, default 20, 1..200) is how many of the newest stored turns
	// of an assistant conversation go back to the model with a new message; only those are read (T-M12-32).
	AssistantHistoryTurns int
	Gemini                Gemini
	Arvan                 Arvan
}

// Arvan holds ARVAN_AI_* — the ArvanCloud AI gateway (docs.arvancloud.ir/fa/aiaas/gateway). Empty key or base URL =
// adapter disabled.
type Arvan struct {
	APIKey string // ARVAN_AI_API_KEY (secret: server .env only; sent as `Authorization: apikey <key>`)
	// BaseURL is ARVAN_AI_BASE_URL: the gateway address ending in /v1 (the panel's «آدرس AI gateway»).
	BaseURL string
}

// AIPrice is one model's rates in USD per 1M tokens.
type AIPrice struct {
	InputPerMTok  float64
	OutputPerMTok float64
	AudioPerMTok  float64 // audio input tokens (Gemini bills them at a higher rate than text)
}

// DefaultAIPrices is the AI_PRICES default (Gemini paid tier list prices, 2026; check before going live).
const DefaultAIPrices = "gemini-flash-latest=0.30/2.50/1.00,gemini-2.5-flash=0.30/2.50/1.00,gemini-2.5-pro=1.25/10.00/1.25"

// ParseAIPrices parses an AI_PRICES value.
func ParseAIPrices(v string) (map[string]AIPrice, error) {
	out := map[string]AIPrice{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		model, rates, ok := strings.Cut(part, "=")
		model = strings.TrimSpace(model)
		if !ok || model == "" {
			return nil, fmt.Errorf("%q is not model=input/output[/audio]", part)
		}
		fields := strings.Split(rates, "/")
		if len(fields) < 2 || len(fields) > 3 {
			return nil, fmt.Errorf("%q is not model=input/output[/audio]", part)
		}
		nums := make([]float64, len(fields))
		for i, f := range fields {
			n, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
			if err != nil || n < 0 || n > 1000 {
				return nil, fmt.Errorf("%q: rate %q is not a number between 0 and 1000", part, f)
			}
			nums[i] = n
		}
		p := AIPrice{InputPerMTok: nums[0], OutputPerMTok: nums[1], AudioPerMTok: nums[0]}
		if len(nums) == 3 {
			p.AudioPerMTok = nums[2]
		}
		out[model] = p
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no model prices")
	}
	return out, nil
}

// Gemini holds GEMINI_* (empty key = provider disabled, AI features answer 503).
type Gemini struct {
	APIKey  string // GEMINI_API_KEY (secret: server .env only)
	Model   string // GEMINI_MODEL (default gemini-flash-latest)
	BaseURL string // GEMINI_BASE_URL: override of the API origin (tests); default generativelanguage.googleapis.com
}

// Companion invite SMS provider ids accepted by COMPANION_SMS_PROVIDER (internal/sms implements them).
const (
	CompanionSMSNone    = "none"    // no SMS: the owner shares the code herself (sms_sent=false)
	CompanionSMSFake    = "fake"    // logs a masked number, sends nothing (dev, tests, stage); never in production
	CompanionSMSGateway = "gateway" // Kavenegar verify/lookup with the invite template (KAVENEGAR_* credentials)
)

// MinCompanionPepperLen is the shortest COMPANION_CODE_PEPPER accepted in production (bytes).
const MinCompanionPepperLen = 32

// Companion holds the «همدم» settings (B-N4-02).
type Companion struct {
	// CodePepper (COMPANION_CODE_PEPPER, secret) keys the HMAC of invite codes at rest. Required (≥ 32 bytes) for every
	// APP_ENV except local / testing / contract: the server refuses to start without it (CheckPepper, T-M11-08 FAM-L1)
	// instead of hashing with the public dev default. Changing it invalidates the open (≤ 7 days) invites.
	CodePepper string
	// SMSProvider is COMPANION_SMS_PROVIDER: none | fake | gateway. Unset → fake outside production, none in
	// production. fake with APP_ENV=production is refused at start-up (it claims an SMS went out).
	SMSProvider string
	// InviteTemplate (KAVENEGAR_TEMPLATE_COMPANION_INVITE, default companion-invite) is the gateway template whose
	// single token is the invite code.
	InviteTemplate string
}

// Learning holds the courses settings (B-N8-01).
type Learning struct {
	// SMSProvider is LEARNING_SMS_PROVIDER: none | fake | gateway (the CompanionSMS* ids). Unset → fake outside
	// production, none in production. fake with APP_ENV=production is refused at start-up.
	SMSProvider string
	// UnlockTemplate (KAVENEGAR_TEMPLATE_COURSE_UNLOCKED, default course-unlocked) is the gateway template of the
	// «دوره … برایت باز شد» SMS, one per course: token10 = course title, token20 = instructor name, token = course id
	// (for a /fa/learn/{id} link).
	UnlockTemplate string
	// UnlockTemplateNeutral (KAVENEGAR_TEMPLATE_COURSE_UNLOCKED_NEUTRAL, default empty) is the wording without the course
	// title for a recipient with «متن خنثی» on (the default, also for a number without an account); token = course id.
	// Empty = such recipients get no SMS, never the regular wording.
	UnlockTemplateNeutral string
}

// devPepperEnvs are the APP_ENV values in which invite codes may be keyed with the public development pepper (T-M11-08,
// FAM-L1 / CMP-L3). Everywhere else (production, staging, beta …) COMPANION_CODE_PEPPER is mandatory.
var devPepperEnvs = map[string]bool{"local": true, "testing": true, "contract": true}

// PepperMissing reports whether invite codes would be keyed with the public development pepper outside local /
// testing / contract. The server then refuses to start (CheckPepper); the invite routes answer 503 as a second line.
func (c Companion) PepperMissing(app App) bool { return c.CodePepper == "" && !devPepperEnvs[app.Env] }

// CheckPepper is the start-up check of the invite pepper (FAM-L1): outside local / testing / contract it must be set
// and at least MinCompanionPepperLen bytes long. internal/http fails the start-up on its error.
func (c Companion) CheckPepper(app App) error {
	if devPepperEnvs[app.Env] {
		return nil
	}
	if c.CodePepper == "" {
		return fmt.Errorf("COMPANION_CODE_PEPPER is required when APP_ENV=%q (invite codes would use the public default)", app.Env)
	}
	if len(c.CodePepper) < MinCompanionPepperLen {
		return fmt.Errorf("COMPANION_CODE_PEPPER: must be at least %d bytes when APP_ENV=%q", MinCompanionPepperLen, app.Env)
	}
	return nil
}

// PrivateNoteKeyLen is the decoded length of PRIVATE_NOTE_KEY (AES-256).
const PrivateNoteKeyLen = 32

// PrivateNotes holds PRIVATE_NOTE_KEY (CB-LOSS-01): the AES-256-GCM key of the private notes stored at rest (the
// loss path's «یادداشت خصوصی»). A secret: base64 of 32 random bytes (openssl rand -base64 32), server .env only.
type PrivateNotes struct {
	// Key is the decoded key; empty → a public development key only when APP_ENV is local or testing, anywhere else
	// the note routes answer 503 (fail closed) instead of encrypting with it.
	Key []byte
	// PreviousKeys (PRIVATE_NOTE_KEY_PREVIOUS, comma-separated base64) still open notes sealed before a rotation;
	// new notes are always sealed with Key.
	PreviousKeys [][]byte
}

// devNoteEnvs are the APP_ENV values in which the public development key may stand in for PRIVATE_NOTE_KEY.
var devNoteEnvs = map[string]bool{"local": true, "testing": true}

// Missing reports whether the private notes are unavailable: no key outside a local / testing environment.
func (p PrivateNotes) Missing(app App) bool { return len(p.Key) == 0 && !devNoteEnvs[app.Env] }

// LabFileKeyLen is the decoded length of LAB_FILE_KEY (AES-256).
const LabFileKeyLen = 32

// LabFiles holds LAB_FILE_KEY (bloom B-N6-06): the AES-256-GCM key of the uploaded lab sheets stored at rest
// (STORAGE_PATH/app/private/labs). A secret: base64 of 32 random bytes (openssl rand -base64 32), server .env only.
type LabFiles struct {
	// Key is the decoded key; empty → a public development key only when APP_ENV is local, testing or contract;
	// anywhere else (stage included) lab uploads and file reads answer 503 (fail closed, B-N6-06b) instead of
	// encrypting with the public key.
	Key []byte
	// PreviousKeys (LAB_FILE_KEY_PREVIOUS, comma-separated base64) still open files sealed before a rotation; new
	// files are always sealed with Key.
	PreviousKeys [][]byte
}

// devLabFileEnvs are the APP_ENV values in which the public development key may stand in for LAB_FILE_KEY.
var devLabFileEnvs = map[string]bool{"local": true, "testing": true, "contract": true}

// Missing reports whether lab files are unavailable: no key outside a local / testing / contract environment.
func (l LabFiles) Missing(app App) bool { return len(l.Key) == 0 && !devLabFileEnvs[app.Env] }

// Files holds FILE_KEY (CB-CORE-05): the AES-256-GCM key of the generic encrypted file storage (internal/files —
// record / claim documents, place photos / licences, product images) and the root of its signed-URL key. A secret:
// base64 of 32 random bytes (openssl rand -base64 32), server .env only. Optional: without it LAB_FILE_KEY is used.
type Files struct {
	// Key is the decoded FILE_KEY (empty → LAB_FILE_KEY, see Resolve).
	Key []byte
	// PreviousKeys (FILE_KEY_PREVIOUS, comma-separated base64) still open files sealed before a rotation.
	PreviousKeys [][]byte
}

// Resolve picks the generic file keys: current = FILE_KEY, else LAB_FILE_KEY; previous = FILE_KEY_PREVIOUS plus
// LAB_FILE_KEY and LAB_FILE_KEY_PREVIOUS (decrypt only — so setting FILE_KEY later keeps the files sealed under
// LAB_FILE_KEY readable). dev = no key at all and APP_ENV local / testing / contract (the caller uses the public
// development key); missing = no key anywhere else (fail closed: the routes answer 503).
func (f Files) Resolve(app App, labs LabFiles) (current []byte, previous [][]byte, dev, missing bool) {
	current = f.Key
	previous = append(previous, f.PreviousKeys...)
	if len(current) == 0 {
		current = labs.Key
	} else if len(labs.Key) > 0 {
		previous = append(previous, labs.Key)
	}
	previous = append(previous, labs.PreviousKeys...)
	if len(current) == 0 {
		dev = devLabFileEnvs[app.Env] // the lab key policy (B-N6-06b): local / testing / contract only
		missing = !dev
	}
	return current, previous, dev, missing
}

// MediaURLKeyLen is the decoded length of MEDIA_URL_KEY.
const MediaURLKeyLen = 32

// Media holds the lesson media pipeline settings (bloom B-N8-02, internal/media, D-81).
type Media struct {
	// URLKey is the decoded MEDIA_URL_KEY (base64 of 32 random bytes, a secret from the server .env only): the HMAC
	// key of the short-lived playback URLs. Empty → a public development key only for APP_ENV local / testing /
	// contract; anywhere else playback answers 503 (fail closed). Uploads do not need it.
	URLKey []byte
	// StoragePath (MEDIA_STORAGE_PATH) is the media root (its own volume in the compose files); empty →
	// STORAGE_PATH/app/private/media.
	StoragePath string
}

// ResolveKey picks the playback URL key: dev = no key and a local / testing / contract environment (the caller uses
// the public development key); missing = no key anywhere else.
func (m Media) ResolveKey(app App) (key []byte, dev, missing bool) {
	if len(m.URLKey) > 0 {
		return m.URLKey, false, false
	}
	dev = devLabFileEnvs[app.Env]
	return nil, dev, !dev
}

// Root is the media root directory ("" when neither MEDIA_STORAGE_PATH nor STORAGE_PATH is set).
func (m Media) Root(storagePath string) string {
	if m.StoragePath != "" {
		return m.StoragePath
	}
	if storagePath == "" {
		return ""
	}
	return strings.TrimRight(storagePath, "/") + "/app/private/media"
}

// Load reads the process environment.
func Load() (*Config, error) { return LoadFrom(os.LookupEnv) }

// LoadFrom reads configuration through lookup (os.LookupEnv in production, a map in tests).
func LoadFrom(lookup func(string) (string, bool)) (*Config, error) {
	e := &env{lookup: lookup}

	cfg := &Config{
		App: App{
			Env:      e.str("APP_ENV", "production"),
			Debug:    e.boolean("APP_DEBUG", false),
			URL:      e.str("APP_URL", "http://localhost"),
			Timezone: e.str("APP_TIMEZONE", "Asia/Tehran"),
		},
		HTTP: HTTP{
			Addr:        e.str("HTTP_ADDR", ":8020"),
			MetricsAddr: e.optional("METRICS_ADDR", DefaultMetricsAddr),
			Timeouts:    loadHTTPTimeouts(e),
		},
		DB: DB{
			Host:     e.required("DB_HOST"),
			Port:     e.integer("DB_PORT", 3306),
			Database: e.required("DB_DATABASE"),
			Username: e.required("DB_USERNAME"),
			Password: e.str("DB_PASSWORD", ""),
			Pool:     loadDBPool(e),
		},
		Redis: Redis{
			Host:     e.required("REDIS_HOST"),
			Port:     e.integer("REDIS_PORT", 6379),
			Username: e.str("REDIS_USERNAME", ""),
			Password: e.str("REDIS_PASSWORD", ""),
			DB:       e.integer("REDIS_DB", 0),
			Prefix:   e.str("REDIS_PREFIX", "ritme-go:"),

			PoolSize:     e.integer("REDIS_POOL_SIZE", DefaultRedisPoolSize),
			DialTimeout:  e.duration("REDIS_DIAL_TIMEOUT", DefaultRedisDialTimeout),
			ReadTimeout:  e.duration("REDIS_READ_TIMEOUT", DefaultRedisReadTimeout),
			WriteTimeout: e.duration("REDIS_WRITE_TIMEOUT", DefaultRedisWriteTimeout),
		},
		CORS: CORS{AllowedOrigins: e.list("CORS_ALLOWED_ORIGINS", DefaultCORSOrigins)},
		Passport: Passport{
			TokenLifetimeDays: e.integer("PASSPORT_TOKEN_LIFETIME_DAYS", 365),
			RefreshWindowDays: e.integer("PASSPORT_REFRESH_WINDOW_DAYS", 30),
		},
		SMS: SMS{
			Provider: e.str("SMS_PROVIDER", "kavenegar"),
			Kavenegar: Kavenegar{
				APIKey:           e.str("KAVENEGAR_API_KEY", ""),
				Sender:           e.str("KAVENEGAR_SENDER", ""),
				TemplateLoginOTP: e.str("KAVENEGAR_TEMPLATE_LOGIN_OTP", "1507703"),
			},
			SMSIR: SMSIR{
				APIKey:     e.str("SMSIR_API_KEY", ""),
				TemplateID: e.integer("SMSIR_TEMPLATE_ID", 511293),
				LineNumber: e.str("SMSIR_LINE_NUMBER", ""),
			},
			OTP: OTPLimits{
				SendShortMax:    e.integer("OTP_SEND_MAX_SHORT", 3),
				SendShortWindow: time.Duration(e.integer("OTP_SEND_SHORT_WINDOW_MINUTES", 15)) * time.Minute,
				SendDailyMax:    e.integer("OTP_SEND_MAX_DAILY", 10),
				SendDailyWindow: time.Duration(e.integer("OTP_SEND_DAILY_WINDOW_HOURS", 24)) * time.Hour,
				FailureMax:      e.integer("OTP_FAILURE_MAX", 10),
				FailureWindow:   time.Duration(e.integer("OTP_FAILURE_WINDOW_HOURS", 24)) * time.Hour,
				LockFor:         time.Duration(e.integer("OTP_LOCK_MINUTES", 60)) * time.Minute,
				SendLock:        time.Duration(e.integer("OTP_SEND_LOCK_SECONDS", 60)) * time.Second,
				// T-M12-01b (R-02): per-number ceilings across every network.
				SendGlobalMax:       e.integer("OTP_SEND_MAX_DAILY_GLOBAL", 30),
				FailureGlobalMax:    e.integer("OTP_FAILURE_MAX_GLOBAL", 50),
				FailureGlobalWindow: time.Duration(e.integer("OTP_FAILURE_GLOBAL_WINDOW_HOURS", 24)) * time.Hour,
			},
		},
		Telegram: Telegram{
			BotToken: e.str("TELEGRAM_BOT_TOKEN", ""),
			ChatID:   e.str("TELEGRAM_CHAT_ID", ""),
			Timeout:  time.Duration(e.integer("TELEGRAM_TIMEOUT", 5)) * time.Second,
		},
		Swagger: Swagger{
			User:     e.str("SWAGGER_USER", "ritme"),
			Password: e.str("SWAGGER_PASSWORD", ""),
		},
		Plus: Plus{
			VATRateBps:  e.integer("PLUS_VAT_RATE_BPS", 1000),
			TrialDays:   e.integer("PLUS_TRIAL_DAYS", 7),
			InvoiceTTL:  time.Duration(e.integer("PLUS_INVOICE_TTL_MINUTES", 30)) * time.Minute,
			CallbackURL: e.str("PLUS_CALLBACK_URL", "http://localhost:3000/plus/return"),
		},
		Payment: Payment{
			Provider: strings.ToLower(e.str("PAYMENT_PROVIDER", "")),
			Timeout:  time.Duration(e.integer("PAYMENT_HTTP_TIMEOUT_SECONDS", 15)) * time.Second,
			Zarinpal: Zarinpal{
				MerchantID: e.str("ZARINPAL_MERCHANT_ID", ""),
				Sandbox:    e.boolean("ZARINPAL_SANDBOX", false),
				BaseURL:    strings.TrimRight(e.str("ZARINPAL_BASE_URL", ""), "/"),
			},
			BazaarPay: BazaarPay{
				Destination: e.str("BAZAARPAY_DESTINATION", ""),
				Token:       e.str("BAZAARPAY_TOKEN", ""),
				BaseURL:     strings.TrimRight(e.str("BAZAARPAY_BASE_URL", ""), "/"),
			},
			Bazaar: StoreBilling{
				PackageName:  e.str("BAZAAR_PACKAGE_NAME", "web.ritme.app"),
				RSAPublicKey: e.str("BAZAAR_RSA_PUBLIC_KEY", ""),
			},
			Myket: StoreBilling{
				PackageName:  e.str("MYKET_PACKAGE_NAME", "web.ritme.app"),
				RSAPublicKey: e.str("MYKET_RSA_PUBLIC_KEY", ""),
			},
			MyketPay: MyketPay{
				AccessToken:  e.str("MYKET_ACCESS_TOKEN", ""),
				ProductTitle: e.str("MYKET_PRODUCT_TITLE", "ریتمی"),
				BaseURL:      strings.TrimRight(e.str("MYKET_API_BASE_URL", ""), "/"),
			},
		},
		AI: AI{
			Provider:        strings.ToLower(e.str("AI_PROVIDER", "")),
			Timeout:         time.Duration(e.integer("AI_HTTP_TIMEOUT_SECONDS", 30)) * time.Second,
			DailyCostCapUSD: e.float("AI_DAILY_COST_CAP_USD", 5),
			// B-N6-05b: per-user daily cost cap.
			UserDailyCostCapUSD:   e.float("AI_USER_DAILY_COST_CAP_USD", 0.25),
			AssistantHistoryTurns: e.integer("AI_ASSISTANT_HISTORY_TURNS", 20),
			Gemini: Gemini{
				APIKey:  e.str("GEMINI_API_KEY", ""),
				Model:   e.str("GEMINI_MODEL", "gemini-flash-latest"),
				BaseURL: strings.TrimRight(e.str("GEMINI_BASE_URL", ""), "/"),
			},
			Arvan: Arvan{
				APIKey:  e.str("ARVAN_AI_API_KEY", ""),
				BaseURL: strings.TrimRight(e.str("ARVAN_AI_BASE_URL", ""), "/"),
			},
		},
		Companion: Companion{
			CodePepper:     e.str("COMPANION_CODE_PEPPER", ""),
			SMSProvider:    strings.ToLower(e.str("COMPANION_SMS_PROVIDER", "")),
			InviteTemplate: e.str("KAVENEGAR_TEMPLATE_COMPANION_INVITE", "companion-invite"),
		},
		ReminderSMS: ReminderSMS{
			Provider:            strings.ToLower(e.str("REMINDER_SMS_PROVIDER", CompanionSMSNone)),
			MedicationTemplate:  e.str("KAVENEGAR_TEMPLATE_MED_REMINDER", "med-reminder"),
			AppointmentTemplate: e.str("KAVENEGAR_TEMPLATE_APPOINTMENT_REMINDER", "appointment-reminder"),
			TodoTemplate:        e.str("KAVENEGAR_TEMPLATE_TODO_REMINDER", "todo-reminder"),
			NeutralTemplate:     e.str("KAVENEGAR_TEMPLATE_REMINDER_NEUTRAL", ""),
			DailyCap:            e.integer("REMINDER_SMS_DAILY_CAP", 8),
		},
		Push: Push{
			VAPIDPublicKey:    e.str("VAPID_PUBLIC_KEY", ""),
			VAPIDPrivateKey:   e.str("VAPID_PRIVATE_KEY", ""),
			Subject:           e.str("VAPID_SUBJECT", "mailto:support@ritme.app"),
			NativePollSeconds: min(max(e.integer("NATIVE_POLL_SECONDS", 1800), 900), 86400),
		},
		Learning: Learning{
			SMSProvider:           strings.ToLower(e.str("LEARNING_SMS_PROVIDER", "")),
			UnlockTemplate:        e.str("KAVENEGAR_TEMPLATE_COURSE_UNLOCKED", "course-unlocked"),
			UnlockTemplateNeutral: e.str("KAVENEGAR_TEMPLATE_COURSE_UNLOCKED_NEUTRAL", ""),
		},
		Telemed: Telemed{
			HoldTTL:             time.Duration(e.integer("TELEMED_HOLD_MINUTES", 10)) * time.Minute,
			CallbackURL:         e.str("TELEMED_CALLBACK_URL", ""), // default: PLUS_CALLBACK_URL's origin (below)
			PlusDiscountPercent: e.integer("TELEMED_PLUS_DISCOUNT_PERCENT", 20),
			VideoProvider:       strings.ToLower(e.str("TELEMED_VIDEO_PROVIDER", "")),
		},
		StoragePath:   strings.TrimRight(e.required("STORAGE_PATH"), "/"),
		RunMigrations: e.boolean("RUN_MIGRATIONS", false),
	}

	if cfg.App.Timezone != "" {
		loc, err := time.LoadLocation(cfg.App.Timezone)
		if err != nil {
			e.fail("APP_TIMEZONE: %v", err)
		}
		cfg.App.Location = loc
	}
	if len(cfg.CORS.AllowedOrigins) == 0 {
		e.fail("CORS_ALLOWED_ORIGINS: no origins after parsing")
	}
	if cfg.Redis.PoolSize < 1 {
		e.fail("REDIS_POOL_SIZE: %d must be at least 1", cfg.Redis.PoolSize)
	}
	if cfg.Plus.VATRateBps < 0 || cfg.Plus.VATRateBps > 10000 {
		e.fail("PLUS_VAT_RATE_BPS: must be between 0 and 10000")
	}
	if cfg.Plus.TrialDays < 1 || cfg.Plus.TrialDays > 90 {
		e.fail("PLUS_TRIAL_DAYS: must be between 1 and 90")
	}
	if cfg.Plus.InvoiceTTL < time.Minute {
		e.fail("PLUS_INVOICE_TTL_MINUTES: must be at least 1")
	}
	cfg.Payment.Provider = DefaultPaymentProvider(cfg.Payment.Provider, cfg.App)
	cfg.Payment.CallbackBaseURL = strings.TrimRight(e.str("PAYMENT_CALLBACK_BASE_URL", cfg.App.URL), "/")
	cfg.Payment.ReturnURLs = append([]string{cfg.Plus.CallbackURL}, e.list("PAYMENT_RETURN_URLS", nil)...)
	if cfg.Telemed.CallbackURL == "" { // B-N7-03: same web origin as the Plus return page
		if u, err := url.Parse(cfg.Plus.CallbackURL); err == nil && u.Host != "" {
			cfg.Telemed.CallbackURL = u.Scheme + "://" + u.Host + "/services/bookings/return"
		}
	}
	if cfg.Telemed.CallbackURL != "" { // the booking return page is always allowed
		cfg.Payment.ReturnURLs = append(cfg.Payment.ReturnURLs, cfg.Telemed.CallbackURL)
	}
	if cfg.Telemed.HoldTTL < 2*time.Minute || cfg.Telemed.HoldTTL > time.Hour {
		e.fail("TELEMED_HOLD_MINUTES: must be between 2 and 60")
	}
	switch cfg.Telemed.VideoProvider { // B-N7-04
	case "":
		cfg.Telemed.VideoProvider = VideoProviderFake
		if cfg.App.IsProduction() {
			cfg.Telemed.VideoProvider = VideoProviderNone
		}
	case VideoProviderNone:
	case VideoProviderFake:
		if cfg.App.IsProduction() {
			e.fail("TELEMED_VIDEO_PROVIDER=fake is not allowed when APP_ENV=production")
		}
	default:
		e.fail("TELEMED_VIDEO_PROVIDER: %q is not one of none, fake", cfg.Telemed.VideoProvider)
	}
	if cfg.Telemed.PlusDiscountPercent < 0 || cfg.Telemed.PlusDiscountPercent > 90 {
		e.fail("TELEMED_PLUS_DISCOUNT_PERCENT: must be between 0 and 90")
	}
	switch cfg.Payment.Provider {
	case PaymentProviderNone, PaymentProviderZarinpal, PaymentProviderBazaarPay, PaymentProviderMyket:
	case PaymentProviderFake:
		if cfg.App.IsProduction() {
			e.fail("PAYMENT_PROVIDER=fake is not allowed when APP_ENV=production (it grants Plus without payment)")
		}
	default:
		e.fail("PAYMENT_PROVIDER: %q is not one of none, fake, zarinpal, bazaarpay, myket", cfg.Payment.Provider)
	}
	cfg.Payment.Channels = map[string]string{}
	for _, pair := range e.list("PAYMENT_CHANNELS", nil) {
		channel, provider, ok := strings.Cut(strings.ToLower(strings.TrimSpace(pair)), ":")
		channel, provider = strings.TrimSpace(channel), strings.TrimSpace(provider)
		switch {
		case !ok || channel == "" || len(channel) > 32 || strings.Trim(channel, "abcdefghijklmnopqrstuvwxyz0123456789_-") != "":
			e.fail("PAYMENT_CHANNELS: %q is not channel:provider", pair)
		case provider == PaymentProviderFake && cfg.App.IsProduction():
			e.fail("PAYMENT_CHANNELS: the fake provider is not allowed when APP_ENV=production")
		case provider != PaymentProviderNone && provider != PaymentProviderFake && provider != PaymentProviderZarinpal && provider != PaymentProviderBazaarPay && provider != PaymentProviderMyket:
			e.fail("PAYMENT_CHANNELS: %q is not one of none, fake, zarinpal, bazaarpay, myket", provider)
		default:
			cfg.Payment.Channels[channel] = provider
		}
	}
	if cfg.Payment.Timeout < time.Second {
		e.fail("PAYMENT_HTTP_TIMEOUT_SECONDS: must be at least 1")
	}
	if cfg.Payment.Provider != PaymentProviderNone { // the URLs are only used while a provider is active
		for _, u := range append([]string{cfg.Payment.CallbackBaseURL}, cfg.Payment.ReturnURLs...) {
			if err := checkPublicURL(u, cfg.App.IsProduction()); err != nil {
				e.fail("payment URL %q (PAYMENT_CALLBACK_BASE_URL / PLUS_CALLBACK_URL / PAYMENT_RETURN_URLS): %v", u, err)
			}
		}
	}
	cfg.AI.Provider = DefaultAIProvider(cfg.AI.Provider, cfg.App)
	switch cfg.AI.Provider {
	case AIProviderNone, AIProviderGemini, AIProviderArvan:
	case AIProviderFake:
		if cfg.App.IsProduction() {
			e.fail("AI_PROVIDER=fake is not allowed when APP_ENV=production (it returns canned fixtures)")
		}
	default:
		e.fail("AI_PROVIDER: %q is not one of none, fake, gemini, arvan", cfg.AI.Provider)
	}
	if cfg.AI.Timeout < time.Second {
		e.fail("AI_HTTP_TIMEOUT_SECONDS: must be at least 1")
	}
	if cfg.AI.DailyCostCapUSD < 0 {
		e.fail("AI_DAILY_COST_CAP_USD: must be 0 or more")
	}
	if n := cfg.AI.AssistantHistoryTurns; n < 1 || n > 200 {
		e.fail("AI_ASSISTANT_HISTORY_TURNS: must be between 1 and 200")
	}
	if cfg.AI.UserDailyCostCapUSD < 0 {
		e.fail("AI_USER_DAILY_COST_CAP_USD: must be 0 or more")
	}
	if prices, err := ParseAIPrices(e.str("AI_PRICES", DefaultAIPrices)); err != nil {
		e.fail("AI_PRICES: %v", err)
	} else {
		cfg.AI.Prices = prices
	}
	if u := cfg.AI.Gemini.BaseURL; u != "" {
		if err := checkPublicURL(u, cfg.App.IsProduction()); err != nil {
			e.fail("GEMINI_BASE_URL %q: %v", u, err)
		}
	}
	cfg.Companion.SMSProvider = DefaultCompanionSMSProvider(cfg.Companion.SMSProvider, cfg.App)
	switch cfg.Companion.SMSProvider {
	case CompanionSMSNone, CompanionSMSGateway:
	case CompanionSMSFake:
		if cfg.App.IsProduction() {
			e.fail("COMPANION_SMS_PROVIDER=fake is not allowed when APP_ENV=production (it reports invites as sent)")
		}
	default:
		e.fail("COMPANION_SMS_PROVIDER: %q is not one of none, fake, gateway", cfg.Companion.SMSProvider)
	}
	switch cfg.ReminderSMS.Provider {
	case "":
		cfg.ReminderSMS.Provider = CompanionSMSNone
	case CompanionSMSNone, CompanionSMSGateway:
	case CompanionSMSFake:
		if cfg.App.IsProduction() {
			e.fail("REMINDER_SMS_PROVIDER=fake is not allowed when APP_ENV=production (it reports SMS as sent)")
		}
	default:
		e.fail("REMINDER_SMS_PROVIDER: %q is not one of none, fake, gateway", cfg.ReminderSMS.Provider)
	}
	if o := cfg.SMS.OTP; o.SendShortMax < 1 || o.SendDailyMax < 1 || o.FailureMax < 1 || o.SendShortWindow <= 0 ||
		o.SendDailyWindow <= 0 || o.FailureWindow <= 0 || o.LockFor <= 0 || o.SendLock <= 0 {
		e.fail("OTP_*: every OTP send cap, failure budget, window and lock must be positive")
	}
	if o := cfg.SMS.OTP; o.SendGlobalMax < o.SendDailyMax || o.FailureGlobalMax < o.FailureMax || o.FailureGlobalWindow <= 0 {
		e.fail("OTP_*_GLOBAL: the per-number global ceilings must be at least the per-network caps, with a positive window")
	}
	if cfg.ReminderSMS.DailyCap < 1 || cfg.ReminderSMS.DailyCap > 48 {
		e.fail("REMINDER_SMS_DAILY_CAP: %d is not between 1 and 48", cfg.ReminderSMS.DailyCap)
	}
	cfg.Learning.SMSProvider = DefaultCompanionSMSProvider(cfg.Learning.SMSProvider, cfg.App)
	switch cfg.Learning.SMSProvider {
	case CompanionSMSNone, CompanionSMSGateway:
	case CompanionSMSFake:
		if cfg.App.IsProduction() {
			e.fail("LEARNING_SMS_PROVIDER=fake is not allowed when APP_ENV=production (it reports SMS as sent)")
		}
	default:
		e.fail("LEARNING_SMS_PROVIDER: %q is not one of none, fake, gateway", cfg.Learning.SMSProvider)
	}
	if p := cfg.Companion.CodePepper; p != "" && !devPepperEnvs[cfg.App.Env] && len(p) < MinCompanionPepperLen {
		e.fail("COMPANION_CODE_PEPPER: must be at least %d bytes outside local / testing / contract", MinCompanionPepperLen)
	}
	if raw := e.str("PRIVATE_NOTE_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != PrivateNoteKeyLen {
			e.fail("PRIVATE_NOTE_KEY: must be the base64 encoding of %d bytes", PrivateNoteKeyLen)
		} else {
			cfg.PrivateNotes.Key = key
		}
	}
	if raw := e.str("LAB_FILE_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != LabFileKeyLen {
			e.fail("LAB_FILE_KEY: must be the base64 encoding of %d bytes", LabFileKeyLen)
		} else {
			cfg.LabFiles.Key = key
		}
	}
	for _, raw := range strings.Split(e.str("LAB_FILE_KEY_PREVIOUS", ""), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != LabFileKeyLen {
			e.fail("LAB_FILE_KEY_PREVIOUS: every entry must be the base64 encoding of %d bytes", LabFileKeyLen)
			continue
		}
		cfg.LabFiles.PreviousKeys = append(cfg.LabFiles.PreviousKeys, key)
	}
	for _, raw := range strings.Split(e.str("PRIVATE_NOTE_KEY_PREVIOUS", ""), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != PrivateNoteKeyLen {
			e.fail("PRIVATE_NOTE_KEY_PREVIOUS: every entry must be the base64 encoding of %d bytes", PrivateNoteKeyLen)
			continue
		}
		cfg.PrivateNotes.PreviousKeys = append(cfg.PrivateNotes.PreviousKeys, key)
	}
	if raw := e.str("FILE_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != LabFileKeyLen {
			e.fail("FILE_KEY: must be the base64 encoding of %d bytes", LabFileKeyLen)
		} else {
			cfg.Files.Key = key
		}
	}
	for _, raw := range strings.Split(e.str("FILE_KEY_PREVIOUS", ""), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != LabFileKeyLen {
			e.fail("FILE_KEY_PREVIOUS: every entry must be the base64 encoding of %d bytes", LabFileKeyLen)
			continue
		}
		cfg.Files.PreviousKeys = append(cfg.Files.PreviousKeys, key)
	}
	if raw := e.str("MEDIA_URL_KEY", ""); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != MediaURLKeyLen {
			e.fail("MEDIA_URL_KEY: must be the base64 encoding of %d bytes", MediaURLKeyLen)
		} else {
			cfg.Media.URLKey = key
		}
	}
	cfg.Media.StoragePath = e.str("MEDIA_STORAGE_PATH", "")
	cfg.Sharing = loadSharing(e, cfg.App)
	cfg.EngineCache = loadEngineCache(e)
	cfg.CycleEngine = loadCycleEngine(e)
	if cfg.App.IsProduction() && cfg.App.Debug {
		e.fail("APP_DEBUG must be false when APP_ENV=production")
	}
	// S-13 (T-M12-07): the committed contract key pair is public; production refuses to start on it.
	if err := passport.CheckStorageKey(cfg.StoragePath, cfg.App.Env); err != nil {
		e.fail("STORAGE_PATH: %v", err)
	}

	if len(e.errs) > 0 {
		return nil, fmt.Errorf("config: %w", errors.Join(e.errs...))
	}
	return cfg, nil
}

// DefaultPaymentProvider resolves an unset PAYMENT_PROVIDER: the fake outside production, none in production (so a
// production deploy without a configured gateway keeps answering 503 instead of granting Plus for free).
func DefaultPaymentProvider(provider string, app App) string {
	if provider != "" {
		return provider
	}
	if app.IsProduction() {
		return PaymentProviderNone
	}
	return PaymentProviderFake
}

// DefaultAIProvider resolves an unset AI_PROVIDER: the fake outside production, none in production.
func DefaultAIProvider(provider string, app App) string {
	if provider != "" {
		return provider
	}
	if app.IsProduction() {
		return AIProviderNone
	}
	return AIProviderFake
}

// DefaultCompanionSMSProvider resolves an unset COMPANION_SMS_PROVIDER: the fake outside production, none in production.
func DefaultCompanionSMSProvider(provider string, app App) string {
	if provider != "" {
		return provider
	}
	if app.IsProduction() {
		return CompanionSMSNone
	}
	return CompanionSMSFake
}

// checkPublicURL accepts an absolute http(s) URL with a host and no credentials; https only in production.
func checkPublicURL(raw string, production bool) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return err
	case u.Scheme != "https" && (production || u.Scheme != "http"):
		return errors.New("must be an absolute https URL (http allowed outside production)")
	case u.Host == "" || u.User != nil:
		return errors.New("must have a host and no user info")
	}
	return nil
}

// env reads variables with Laravel's env() semantics: "null"/"(null)" and
// "empty"/"(empty)" mean empty, surrounding quotes are stripped, and an empty
// value falls back to the default.
type env struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (e *env) fail(format string, args ...any) {
	e.errs = append(e.errs, fmt.Errorf(format, args...))
}

func (e *env) raw(key string) string {
	v, ok := e.lookup(key)
	if !ok {
		return ""
	}
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	}
	switch strings.ToLower(v) {
	case "null", "(null)", "empty", "(empty)":
		return ""
	}
	return v
}

func (e *env) str(key, def string) string {
	if v := e.raw(key); v != "" {
		return v
	}
	return def
}

// optional is str with one difference: a variable that is set but empty means "" (off), not the default.
func (e *env) optional(key, def string) string {
	if _, ok := e.lookup(key); !ok {
		return def
	}
	return e.raw(key)
}

func (e *env) required(key string) string {
	v := e.raw(key)
	if v == "" {
		e.fail("%s is required", key)
	}
	return v
}

func (e *env) integer(key string, def int) int {
	v := e.raw(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.fail("%s: %q is not an integer", key, v)
		return def
	}
	return n
}

func (e *env) float(key string, def float64) float64 {
	v := e.raw(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		e.fail("%s: %q is not a number", key, v)
		return def
	}
	return n
}

func (e *env) boolean(key string, def bool) bool {
	switch strings.ToLower(e.raw(key)) {
	case "":
		return def
	case "true", "(true)", "1", "on", "yes":
		return true
	case "false", "(false)", "0", "off", "no":
		return false
	default:
		e.fail("%s: %q is not a boolean", key, e.raw(key))
		return def
	}
}

// loadDBPool reads DB_MAX_OPEN, DB_MAX_IDLE, DB_CONN_MAX_LIFETIME and DB_CONN_MAX_IDLE_TIME.
func loadDBPool(e *env) DBPool {
	p := DBPool{
		MaxOpen:         e.integer("DB_MAX_OPEN", DefaultDBMaxOpen),
		ConnMaxLifetime: e.duration("DB_CONN_MAX_LIFETIME", DefaultDBConnMaxLifetime),
		ConnMaxIdleTime: e.duration("DB_CONN_MAX_IDLE_TIME", DefaultDBConnMaxIdleTime),
	}
	if p.MaxOpen < 1 {
		e.fail("DB_MAX_OPEN: %d must be at least 1", p.MaxOpen)
	}
	p.MaxIdle = e.integer("DB_MAX_IDLE", p.MaxOpen)
	if p.MaxIdle < 1 || p.MaxIdle > p.MaxOpen {
		e.fail("DB_MAX_IDLE: %d must be between 1 and DB_MAX_OPEN (%d)", p.MaxIdle, p.MaxOpen)
	}
	return p
}

// loadHTTPTimeouts reads HTTP_READ_TIMEOUT, HTTP_WRITE_TIMEOUT, HTTP_IDLE_TIMEOUT, HTTP_REQUEST_TIMEOUT and
// HTTP_MEDIA_TIMEOUT.
func loadHTTPTimeouts(e *env) HTTPTimeouts {
	return HTTPTimeouts{
		Read:    e.duration("HTTP_READ_TIMEOUT", DefaultHTTPReadTimeout),
		Write:   e.duration("HTTP_WRITE_TIMEOUT", DefaultHTTPWriteTimeout),
		Idle:    e.duration("HTTP_IDLE_TIMEOUT", DefaultHTTPIdleTimeout),
		Request: e.duration("HTTP_REQUEST_TIMEOUT", DefaultHTTPRequestTimeout),
		Media:   e.duration("HTTP_MEDIA_TIMEOUT", DefaultHTTPMediaTimeout),
	}
}

// duration reads a positive Go duration ("5m", "90s") or a whole number of seconds ("300").
func (e *env) duration(key string, def time.Duration) time.Duration {
	v := e.raw(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		n, nerr := strconv.Atoi(v)
		if nerr != nil {
			e.fail("%s: %q is not a duration", key, v)
			return def
		}
		d = time.Duration(n) * time.Second
	}
	if d <= 0 {
		e.fail("%s: %q must be positive", key, v)
		return def
	}
	return d
}

// list mirrors cors.php: explode on ",", trim, drop empties.
func (e *env) list(key string, def []string) []string {
	v := e.raw(key)
	if v == "" {
		return append([]string(nil), def...)
	}
	out := make([]string, 0)
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

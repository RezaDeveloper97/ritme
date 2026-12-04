package languages

import (
	"log/slog"
	"slices"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// namespaceOf is TranslationController::namespace: the requested namespace when it
// exists, else the first one ("common" when there are none).
func namespaceOf(requested string, namespaces []string) string {
	if slices.Contains(namespaces, requested) {
		return requested
	}
	if len(namespaces) > 0 {
		return namespaces[0]
	}
	return "common"
}

// scopeServer selects the server texts (the API's own translator groups) instead of the app's UI strings.
const scopeServer = "server"

// scopeOf is "app" (UI-string namespaces, the default) or "server".
func scopeOf(s string) string {
	if s == scopeServer {
		return scopeServer
	}
	return "app"
}

// Translations is GET /languages/:id/translations?namespace=&scope=: the language's own strings
// for one namespace next to the default language's (reference), one row per key of
// either, sorted by key. scope=server lists the API's own texts (error messages, alerts,
// card copy — Bundles.ServerGroups) instead of the app's UI strings.
func (h *Handlers) Translations(c fiber.Ctx) error {
	l, err := h.find(c)
	if err != nil {
		return err
	}
	langs := h.reg.All(c.Context())
	def := langs.DefaultCode()
	scope := scopeOf(c.Query("scope"))
	namespaces := h.bundles.Namespaces(def)
	raw := h.bundles.Raw
	if scope == scopeServer {
		namespaces, raw = h.bundles.ServerGroups(), h.bundles.ServerRaw
	}
	ns := namespaceOf(c.Query("namespace"), namespaces)
	current := Flatten(raw(l.Code, ns))
	reference := Flatten(raw(def, ns))
	var keys []string
	for k := range reference {
		keys = append(keys, k)
	}
	for k := range current {
		if _, dup := reference[k]; !dup {
			keys = append(keys, k)
		}
	}
	SortKeys(keys)
	rows := make([]*jsonx.OrderedMap, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, jsonx.Obj("key", k, "value", current[k], "reference", reference[k]))
	}
	return httpadmin.OK(c, jsonx.Obj(
		"language", languageJSON(l),
		"scope", scope,
		"namespaces", jsonx.List(namespaces),
		"namespace", ns,
		"rows", rows,
		"default_code", def,
		"default_name", langs.Name(def),
		"is_default_locale", l.Code == def,
	))
}

// UpdateTranslations is PUT /languages/:id/translations {namespace, rows: [{key, value}]}:
// replaces the language's stored strings for the namespace (empty values are dropped so
// they fall back to the default language). Rows are a list, not a map, because keys
// contain dots.
func (h *Handlers) UpdateTranslations(c fiber.Ctx) error {
	l, err := h.find(c)
	if err != nil {
		return err
	}
	def := h.reg.DefaultCode(c.Context())
	scope := scopeOf(httpadmin.String(validation.Input(c), "scope"))
	namespaces := h.bundles.Namespaces(def)
	if scope == scopeServer {
		namespaces = h.bundles.ServerGroups()
	}
	ns := namespaceOf(httpadmin.String(validation.Input(c), "namespace"), namespaces)
	data, err := form.Validate(c, validation.Rules{
		validation.F("rows", "nullable|array"),
		validation.F("rows.*.key", "required|string|max:255"),
		validation.F("rows.*.value", "nullable|string"),
	})
	if err != nil {
		return err
	}
	flat := map[string]string{}
	var order []string
	rows, _ := data.Get("rows")
	_, items := phpval.Entries(rows)
	for _, it := range items {
		key := phpval.ToString(mustGet(it, "key"))
		if _, dup := flat[key]; !dup {
			order = append(order, key)
		}
		flat[key] = phpval.ToString(mustGet(it, "value"))
	}
	saved := len(order)
	if scope == scopeServer {
		if saved, err = h.bundles.WriteServerGroup(l.Code, ns, flat, order); err != nil {
			return err
		}
	} else if err := h.bundles.WriteNamespace(l.Code, ns, Unflatten(flat, order)); err != nil {
		return err
	}
	httpadmin.Audit(c, h.logger, "language.translations", "language", l.ID, slog.String("scope", scope),
		slog.String("namespace", ns), slog.Int("rows", saved))
	return httpadmin.OK(c, jsonx.Obj("language", languageJSON(l), "scope", scope, "namespace", ns, "saved", saved),
		"Translations saved.")
}

func mustGet(v any, key string) any {
	x, _ := phpval.Get(v, key)
	return x
}

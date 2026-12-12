package screens

import (
	"context"
	"fmt"
	"slices"

	"github.com/faustyu/gh-notify-go/internal/events/render"
	"github.com/faustyu/gh-notify-go/internal/i18n"
	"github.com/faustyu/gh-notify-go/internal/tg/ui"
)

type filtersScreen struct {
	store Store
	loc   *i18n.Bundle
}

func NewFilters(store Store, loc *i18n.Bundle) ui.Screen {
	return filtersScreen{store: store, loc: loc}
}

func (f filtersScreen) Name() string { return "filters" }

// filterKinds maps the stored kind to its i18n key.
var filterKinds = []struct {
	kind    string
	key     string
	icon    string
	example string
}{
	{"author", "filters.kind.author", render.EmojiProfile, "dependabot*"},
	{"branch", "filters.kind.branch", render.EmojiBranch, "release/*"},
	{"label", "filters.kind.label", render.EmojiTag, "dependencies"},
	{"action", "filters.kind.action", render.EmojiBolt, "closed"},
}

func (f filtersScreen) Render(ctx context.Context, s ui.Session) (ui.View, error) {
	l := f.loc.Localizer(s.Lang)
	integration := s.Params["integration"]

	list, err := f.store.FiltersForIntegration(ctx, mustAtoi64(integration))
	if err != nil {
		return ui.View{}, err
	}

	text := render.Emoji(render.EmojiBlocked, "🚫") + " <b>" + l.T("filters.title") + "</b>\n\n" +
		render.Escape(s.Params["name"]) + "\n\n" + l.T("filters.intro") + "\n\n"
	var rows [][]ui.Button
	if len(list) == 0 {
		text += l.T("filters.empty")
	} else {
		text += l.T("filters.hint")
		for _, flt := range list {
			rows = append(rows, []ui.Button{{
				Label: l.T("filters.entry",
					"kind", kindLabel(l, flt.Kind), "value", flt.Value),
				Icon:   render.EmojiRemove,
				Screen: "a_filter_del",
				Params: ui.Params{
					"filter":      fmt.Sprint(flt.ID),
					"integration": integration,
					"name":        s.Params["name"],
				},
			}})
		}
	}

	addButtons := make([]ui.Button, 0, len(filterKinds))
	for _, k := range filterKinds {
		addButtons = append(addButtons, ui.Button{
			Label:  l.T("filters.add", "label", l.T(k.key)),
			Icon:   k.icon,
			Screen: "a_filter_add",
			Params: ui.Params{"integration": integration, "kind": k.kind, "name": s.Params["name"]},
		})
	}
	for row := range slices.Chunk(addButtons, 2) {
		rows = append(rows, row)
	}
	rows = append(rows, []ui.Button{{
		Label: l.T("filters.guide_button"), Icon: render.EmojiInfo, Screen: "filters_guide",
	}})

	return ui.View{Text: text, Rows: rows}, nil
}

type filtersGuide struct {
	loc *i18n.Bundle
}

func NewFiltersGuide(loc *i18n.Bundle) ui.Screen {
	return filtersGuide{loc: loc}
}

func (filtersGuide) Name() string { return "filters_guide" }

func (f filtersGuide) Render(_ context.Context, s ui.Session) (ui.View, error) {
	return ui.View{Text: f.loc.Localizer(s.Lang).T("filters.guide")}, nil
}

// FilterPrompt gives an example for the chosen kind in the ForceReply prompt.
func FilterPrompt(l *i18n.Localizer, kind string) string {
	for _, k := range filterKinds {
		if k.kind == kind {
			return l.T("prompt.filter", "kind", l.T(k.key), "example", k.example)
		}
	}
	return l.T("prompt.filter", "kind", kind, "example", "*")
}

func kindLabel(l *i18n.Localizer, kind string) string {
	for _, k := range filterKinds {
		if k.kind == kind {
			return l.T(k.key)
		}
	}
	return kind
}

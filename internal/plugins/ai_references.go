package plugins

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"block/internal/model"
)

// AIReferenceContrib is data only. Opening the picker never starts a plugin,
// reveals a query or lets a provider replace a preview with different content.
type AIReferenceContrib struct {
	ID      string        `json:"id"`
	Title   LocalizedText `json:"title"`
	Preview LocalizedText `json:"preview"`
}

func (r AIReferenceContrib) validate(check func(string, LocalizedText) error) error {
	for _, f := range []struct {
		name  string
		text  LocalizedText
		limit int
	}{{"title", r.Title, 48}, {"preview", r.Preview, 256}} {
		field := "contributes.ai_references." + f.name
		if err := check(field, f.text); err != nil {
			return err
		}
		for _, s := range []string{f.text.Zh, f.text.En} {
			if utf8.RuneCountInString(s) > f.limit {
				return fmt.Errorf("%s exceeds %d characters", field, f.limit)
			}
			for _, ch := range s {
				if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) || ch == '\u2028' || ch == '\u2029' {
					return fmt.Errorf("%s must be plain single-line text", field)
				}
			}
		}
	}
	return nil
}

// AIReferences only exposes visible contributions from enabled plugins.
func (s *Supervisor) AIReferences() []model.PluginReference {
	loc := s.Locale()
	var out []model.PluginReference
	for _, a := range s.enabledContribs(func(c *Contributes) bool { return len(c.AIReferences) > 0 }) {
		if !s.activeNoteSelected(a.Manifest.ID) {
			continue
		}
		for _, r := range a.Manifest.Contributes.AIReferences {
			out = append(out, model.PluginReference{
				PluginID: a.Manifest.ID, ID: r.ID, Title: r.Title.Resolve(loc), Preview: r.Preview.Resolve(loc),
			})
		}
	}
	return out
}

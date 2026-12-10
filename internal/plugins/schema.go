package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type ItemKind string

const (
	KindSegmented ItemKind = "segmented"
	KindInput     ItemKind = "input"
	KindFolder    ItemKind = "folder"
	KindSecret    ItemKind = "secret"
	KindSelect    ItemKind = "select"
	KindChecklist ItemKind = "checklist"
	KindGroup     ItemKind = "group"
	KindSwitch    ItemKind = "switch"
	KindActions   ItemKind = "actions"
	KindKV        ItemKind = "kv"
	KindMetrics   ItemKind = "metrics"
	KindTreemap   ItemKind = "treemap"
	KindPreview   ItemKind = "preview"
	KindLogList   ItemKind = "log_list"
	KindIconStrip ItemKind = "icon_strip"
	KindProgress  ItemKind = "progress"
)

type ButtonVariant string

const (
	VariantPrimary   ButtonVariant = "primary"
	VariantSecondary ButtonVariant = "secondary"
	VariantDanger    ButtonVariant = "danger"
	VariantLink      ButtonVariant = "link"
)

type UIOption struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Detail  string `json:"detail,omitempty"`
	Badge   string `json:"badge,omitempty"`
	Tooltip string `json:"tooltip,omitempty"`
	Tone    string `json:"tone,omitempty"`
	Channel string `json:"channel,omitempty"`
}

type UIButton struct {
	ID           string        `json:"id"`
	Label        string        `json:"label"`
	Variant      ButtonVariant `json:"variant"`
	BusyLabel    string        `json:"busy_label,omitempty"`
	SuccessLabel string        `json:"success_label,omitempty"`
	ErrorLabel   string        `json:"error_label,omitempty"`
	RetryLabel   string        `json:"retry_label,omitempty"`
	Icon         *UIIcon       `json:"icon,omitempty"`
}

type UIKVRow struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	Tooltip string `json:"tooltip,omitempty"`
	Icon    *UIIcon `json:"icon,omitempty"`
}

// UIIcon references either a host built-in glyph by name or an inline
// Scheme A two-tone vector (same shape as DuoIconSpec).
type UIIcon struct {
	Name        string   `json:"name,omitempty"`
	ViewBox     string   `json:"view_box,omitempty"`
	FillPaths   []string `json:"fill_paths,omitempty"`
	StrokePaths []string `json:"stroke_paths,omitempty"`
	AccentPaths []string `json:"accent_paths,omitempty"`
	Tooltip     string   `json:"tooltip,omitempty"`
	Chip        string   `json:"chip,omitempty"`
	Dot         bool     `json:"dot,omitempty"`
}

// UnmarshalJSON accepts either a built-in icon name string ("refresh") or a
// structured UIIcon object while preserving strict unknown-field checks.
func (ic *UIIcon) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var name string
		if err := json.Unmarshal(trimmed, &name); err != nil {
			return err
		}
		*ic = UIIcon{Name: strings.TrimSpace(name)}
		return nil
	}
	type uiIconAlias UIIcon
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var alias uiIconAlias
	if err := dec.Decode(&alias); err != nil {
		return err
	}
	*ic = UIIcon(alias)
	return nil
}

// Spec returns the inline vector form of the icon.
func (ic UIIcon) Spec() DuoIconSpec {
	return DuoIconSpec{ViewBox: ic.ViewBox, FillPaths: ic.FillPaths, StrokePaths: ic.StrokePaths, AccentPaths: ic.AccentPaths}
}

// IconFromSpec wraps a DuoIconSpec as a UIIcon.
func IconFromSpec(spec DuoIconSpec) *UIIcon {
	return &UIIcon{ViewBox: spec.ViewBox, FillPaths: spec.FillPaths, StrokePaths: spec.StrokePaths, AccentPaths: spec.AccentPaths}
}

const maxIconStripIcons = 32

func validateUIIcon(field string, ic UIIcon) error {
	if err := checkUserText(field+".tooltip", ic.Tooltip, false); err != nil {
		return err
	}
	if ic.Chip != "" || ic.Dot {
		if ic.Name != "" || len(ic.StrokePaths) > 0 || len(ic.FillPaths) > 0 || len(ic.AccentPaths) > 0 {
			return fmt.Errorf("%s uses either chip/dot or an icon, not both", field)
		}
		if utf8.RuneCountInString(ic.Chip) > 16 {
			return fmt.Errorf("%s.chip allows at most 16 characters", field)
		}
		return checkText(field+".chip", ic.Chip, false)
	}
	if ic.Name != "" {
		if len(ic.StrokePaths) > 0 || len(ic.FillPaths) > 0 || len(ic.AccentPaths) > 0 {
			return fmt.Errorf("%s uses either name or paths, not both", field)
		}
		if len(ic.Name) > 64 {
			return fmt.Errorf("%s.name is too long", field)
		}
		for _, r := range ic.Name {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return fmt.Errorf("%s.name %q must use lowercase letters, digits, or '-'", field, ic.Name)
			}
		}
		return nil
	}
	return validateContribIcon(field, ic.Spec())
}

type UIMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Tone  string `json:"tone,omitempty"`
}

type UITreemapSummary struct {
	TotalLabel string     `json:"total_label,omitempty"`
	TotalValue string     `json:"total_value"`
	SubText    string     `json:"sub_text,omitempty"`
	Metrics    []UIMetric `json:"metrics,omitempty"`
}

type UITreemapEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Bytes uint64 `json:"bytes"`
	Count int    `json:"count,omitempty"`
}

type UITreemapTile struct {
	ID        string           `json:"id"`
	Label     string           `json:"label"`
	Detail    string           `json:"detail,omitempty"`
	Bytes     uint64           `json:"bytes"`
	FileCount int              `json:"file_count,omitempty"`
	Color     string           `json:"color,omitempty"`
	Entries   []UITreemapEntry `json:"entries,omitempty"`
}

type UILogEntry struct {
	Title    string   `json:"title"`
	SubText  string   `json:"sub_text,omitempty"`
	Time     string   `json:"time,omitempty"`
	Status   string   `json:"status,omitempty"`
	Tone     string   `json:"tone,omitempty"`
	Ratio    float64  `json:"ratio,omitempty"`
	Tooltip  string   `json:"tooltip,omitempty"`
	ActionID string   `json:"action_id,omitempty"`
	CopyText string   `json:"copy_text,omitempty"`
	MediaURL string   `json:"media_url,omitempty"`
	FileName string   `json:"file_name,omitempty"`
	Kind     string   `json:"kind,omitempty"`    // "" | "event" | "span"
	Badge    string   `json:"badge,omitempty"`   // short pill label for span rows
	Span     string   `json:"span,omitempty"`    // time range label e.g. "16:09 → 16:53"
	Tags     []string `json:"tags,omitempty"`    // compact chips for grouped files/items
	Details  []string `json:"details,omitempty"` // expandable check timestamps/lines
}

type UIPreviewCard struct {
	Badge string `json:"badge,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type UIPreview struct {
	Variant  string          `json:"variant,omitempty"` // "article" | "cards" | "diff" | "plan"
	Palette  string          `json:"palette,omitempty"` // "ocean" | "paper" | "ink" | "warm"
	Badge    string          `json:"badge,omitempty"`
	Title    string          `json:"title"`
	Subtitle string          `json:"subtitle,omitempty"`
	Before   string          `json:"before,omitempty"`
	After    string          `json:"after,omitempty"`
	Body     string          `json:"body,omitempty"`
	Cards    []UIPreviewCard `json:"cards,omitempty"`
}

// UIVisibleWhen conditionally shows a UIItem based on another form control's current value.
type UIVisibleWhen struct {
	ControlID string   `json:"control_id"`
	Equals    any      `json:"equals,omitempty"`
	In        []string `json:"in,omitempty"`
}

type UIItem struct {
	Kind             ItemKind          `json:"kind"`
	ID               string            `json:"id,omitempty"`
	Label            string            `json:"label,omitempty"`
	Layout           string            `json:"layout,omitempty"`  // "" | "full" | "stacked"
	Variant          string            `json:"variant,omitempty"` // log_list: "" | "list" | "timeline"
	Value            any               `json:"value,omitempty"`
	Autosave         string            `json:"autosave,omitempty"`
	Placeholder      string            `json:"placeholder,omitempty"`
	Multiline        bool              `json:"multiline,omitempty"` // input: multi-line text area
	AcceptExtensions []string          `json:"accept_extensions,omitempty"`
	AddFolder        bool              `json:"add_folder,omitempty"`
	Options          []UIOption        `json:"options,omitempty"`
	Fields           []UIItem          `json:"fields,omitempty"`
	Buttons          []UIButton        `json:"buttons,omitempty"`
	Rows             []UIKVRow         `json:"rows,omitempty"`
	Metrics          []UIMetric        `json:"metrics,omitempty"`
	Summary          *UITreemapSummary `json:"summary,omitempty"`
	Tiles            []UITreemapTile   `json:"tiles,omitempty"`
	TotalBytes       uint64            `json:"total_bytes,omitempty"`
	Preview          *UIPreview        `json:"preview,omitempty"`
	EmptyText        string            `json:"empty_text,omitempty"`
	Entries          []UILogEntry      `json:"entries,omitempty"`
	VisibleWhen      *UIVisibleWhen    `json:"visible_when,omitempty"`
	Icon             *UIIcon           `json:"icon,omitempty"`
	Icons            []UIIcon          `json:"icons,omitempty"`
	Channel          string            `json:"channel,omitempty"`
	Status           string            `json:"status,omitempty"`
	Tone             string            `json:"tone,omitempty"`
	Progress         *float64          `json:"progress,omitempty"`
	Tooltip          string            `json:"tooltip,omitempty"`
}

type UICard struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Meta             string   `json:"meta,omitempty"`
	Badge            string   `json:"badge,omitempty"`
	Collapsible      bool     `json:"collapsible,omitempty"`
	DefaultCollapsed bool     `json:"default_collapsed,omitempty"`
	Items            []UIItem `json:"items"`
}

// ActionProgress captures live progress reported by a plugin during an active
// action via host.action.progress or declaratively on UIPage.Progress.
type ActionProgress struct {
	Channel     string // optional channel ID for independent per-page/target progress
	HasProgress bool
	Progress    float64 // 0..1 ratio when HasProgress is true
	Done        int     // completed items when Total > 0
	Total       int     // total items when > 0
	Label       string  // optional short override label
	Tone        string  // optional status tone: "" | "accent" | "info" | "success" | "warning" | "danger"
	Running     bool    // true while channel work is actively in-flight
}

type UIPage struct {
	Title             string     `json:"title"`
	Status            string     `json:"status,omitempty"`
	Progress          *float64   `json:"progress,omitempty"`
	RefreshIntervalMs int        `json:"refresh_interval_ms,omitempty"`
	HeaderActions     []UIButton `json:"header_actions,omitempty"`
	Cards             []UICard   `json:"cards"`
}

// HasHeaderAction reports whether actionID matches any button in HeaderActions.
func (p *UIPage) HasHeaderAction(actionID string) bool {
	if p == nil || actionID == "" {
		return false
	}
	for _, b := range p.HeaderActions {
		if b.ID == actionID {
			return true
		}
	}
	return false
}

func DecodePageStrict(raw json.RawMessage) (*UIPage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var page UIPage
	if err := dec.Decode(&page); err != nil {
		return nil, fmt.Errorf("strict decode UIPage: %w", err)
	}
	if err := page.Validate(); err != nil {
		return nil, err
	}
	return &page, nil
}

// DecodePageLenient decodes and validates a UIPage for local dev plugins,
// ignoring unknown fields, defaulting missing button variant to "secondary",
// allowing empty log_list.empty_text, and coercing "true"/"false" strings to bool.
func DecodePageLenient(raw json.RawMessage) (*UIPage, []string, error) {
	normalized, warnings, err := normalizeLenientPageJSON(raw)
	if err != nil {
		return nil, warnings, fmt.Errorf("lenient decode UIPage: %w", err)
	}
	var page UIPage
	if err := json.Unmarshal(normalized, &page); err != nil {
		return nil, warnings, fmt.Errorf("lenient decode UIPage: %w", err)
	}
	valWarnings, err := page.validateLenient()
	warnings = append(warnings, valWarnings...)
	if err != nil {
		return nil, warnings, err
	}
	return &page, warnings, nil
}

func coerceStringBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

var knownUIIconKeys = map[string]bool{
	"name":         true,
	"view_box":     true,
	"fill_paths":   true,
	"stroke_paths": true,
	"accent_paths": true,
	"tooltip":      true,
	"chip":         true,
	"dot":          true,
}

func sanitizeLenientUIIcon(raw any) any {
	m, ok := raw.(map[string]any)
	if !ok {
		return raw
	}
	if b, ok := coerceStringBool(m["dot"]); ok {
		m["dot"] = b
	}
	for k := range m {
		if !knownUIIconKeys[k] {
			delete(m, k)
		}
	}
	return m
}

func normalizeLenientButtonSlice(arr []any, prefix string, warnings *[]string) {
	for i, elem := range arr {
		b, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		if v, _ := b["variant"].(string); strings.TrimSpace(v) == "" {
			b["variant"] = string(VariantSecondary)
			*warnings = append(*warnings, fmt.Sprintf("%s[%d].variant missing; defaulted to %q", prefix, i, VariantSecondary))
		}
		if ic, exists := b["icon"]; exists && ic != nil {
			b["icon"] = sanitizeLenientUIIcon(ic)
		}
	}
}

func normalizeLenientUIItem(item map[string]any, prefix string, warnings *[]string) {
	if b, ok := coerceStringBool(item["add_folder"]); ok {
		item["add_folder"] = b
	}
	if ic, exists := item["icon"]; exists && ic != nil {
		item["icon"] = sanitizeLenientUIIcon(ic)
	}
	if iconsArr, ok := item["icons"].([]any); ok {
		for i := range iconsArr {
			iconsArr[i] = sanitizeLenientUIIcon(iconsArr[i])
		}
	}
	if rows, ok := item["rows"].([]any); ok {
		for _, re := range rows {
			if rm, ok := re.(map[string]any); ok {
				if ic, exists := rm["icon"]; exists && ic != nil {
					rm["icon"] = sanitizeLenientUIIcon(ic)
				}
			}
		}
	}
	if btns, ok := item["buttons"].([]any); ok {
		normalizeLenientButtonSlice(btns, prefix+".buttons", warnings)
	}
	if fields, ok := item["fields"].([]any); ok {
		for fi, fe := range fields {
			if fm, ok := fe.(map[string]any); ok {
				normalizeLenientUIItem(fm, fmt.Sprintf("%s.fields[%d]", prefix, fi), warnings)
			}
		}
	}
	kind, _ := item["kind"].(string)
	if kind == string(KindSwitch) {
		if b, ok := coerceStringBool(item["value"]); ok {
			if _, wasStr := item["value"].(string); wasStr {
				*warnings = append(*warnings, prefix+".value string coerced to boolean")
			}
			item["value"] = b
		}
	}
}

func normalizeLenientPageJSON(raw json.RawMessage) ([]byte, []string, error) {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, nil, err
	}
	if root == nil {
		return nil, nil, errors.New("page must be a JSON object")
	}
	var warnings []string
	if ha, ok := root["header_actions"].([]any); ok {
		normalizeLenientButtonSlice(ha, "page.header_actions", &warnings)
	}
	if cards, ok := root["cards"].([]any); ok {
		for ci, ce := range cards {
			cm, ok := ce.(map[string]any)
			if !ok {
				continue
			}
			if b, ok := coerceStringBool(cm["collapsible"]); ok {
				cm["collapsible"] = b
			}
			if b, ok := coerceStringBool(cm["default_collapsed"]); ok {
				cm["default_collapsed"] = b
			}
			if items, ok := cm["items"].([]any); ok {
				for ii, ie := range items {
					if im, ok := ie.(map[string]any); ok {
						normalizeLenientUIItem(im, fmt.Sprintf("page.cards[%d].items[%d]", ci, ii), &warnings)
					}
				}
			}
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		return nil, warnings, err
	}
	return out, warnings, nil
}

// IsItemVisible evaluates item.VisibleWhen against the current form control values map.
func IsItemVisible(item UIItem, values map[string]any) bool {
	cond := item.VisibleWhen
	if cond == nil || strings.TrimSpace(cond.ControlID) == "" {
		return true
	}
	cur, exists := values[cond.ControlID]
	if !exists {
		return false
	}
	if len(cond.In) > 0 {
		curStr := fmt.Sprintf("%v", cur)
		for _, allowed := range cond.In {
			if curStr == allowed {
				return true
			}
		}
		return false
	}
	if cond.Equals != nil {
		switch want := cond.Equals.(type) {
		case bool:
			got, ok := cur.(bool)
			return ok && got == want
		case string:
			got, ok := cur.(string)
			return ok && got == want
		default:
			return fmt.Sprintf("%v", cur) == fmt.Sprintf("%v", want)
		}
	}
	return true
}

// Page size caps keep one plugin response from stalling every UI frame.
const (
	maxPageCards = 64
	maxPageItems = 400
)

func (p *UIPage) Validate() error {
	_, err := p.validateWithLenient(false)
	return err
}

func (p *UIPage) validateLenient() ([]string, error) {
	return p.validateWithLenient(true)
}

func (p *UIPage) validateWithLenient(lenient bool) ([]string, error) {
	var warnings []string
	checkT := func(field, val string, required bool) error {
		if lenient {
			if required && strings.TrimSpace(val) == "" {
				return fmt.Errorf("%s is required", field)
			}
			if ContainsEmoji(val) {
				warnings = append(warnings, fmt.Sprintf("%s contains emoji (allowed in local dev)", field))
			}
			return nil
		}
		return checkText(field, val, required)
	}
	if lenient && strings.TrimSpace(p.Title) == "" {
		p.Title = "Plugin"
		warnings = append(warnings, "page.title missing; defaulted to \"Plugin\"")
	}
	if err := checkT("page.title", p.Title, true); err != nil {
		return warnings, err
	}
	if err := checkUserText("page.status", p.Status, false); err != nil {
		return warnings, err
	}
	if p.Progress != nil && !(*p.Progress >= 0 && *p.Progress <= 1) {
		return warnings, fmt.Errorf("page.progress must be between 0 and 1, got %v", *p.Progress)
	}
	if p.RefreshIntervalMs != 0 && (p.RefreshIntervalMs < 500 || p.RefreshIntervalMs > 60000) {
		return warnings, fmt.Errorf("page.refresh_interval_ms must be 0 or between 500 and 60000, got %d", p.RefreshIntervalMs)
	}
	seenActionIDs := map[string]bool{}
	for i := range p.HeaderActions {
		if lenient && strings.TrimSpace(string(p.HeaderActions[i].Variant)) == "" {
			p.HeaderActions[i].Variant = VariantSecondary
		}
		if err := validateButtonWithLenient(fmt.Sprintf("page.header_actions[%d]", i), p.HeaderActions[i], seenActionIDs, lenient, &warnings); err != nil {
			return warnings, err
		}
	}
	if len(p.Cards) == 0 {
		return warnings, errors.New("page.cards must contain at least one card")
	}
	if len(p.Cards) > maxPageCards {
		return warnings, fmt.Errorf("page.cards allows at most %d cards", maxPageCards)
	}
	totalItems := 0
	for _, card := range p.Cards {
		totalItems += len(card.Items)
	}
	if totalItems > maxPageItems {
		return warnings, fmt.Errorf("page allows at most %d items across all cards, got %d", maxPageItems, totalItems)
	}
	seenCardIDs := map[string]bool{}
	seenControlIDs := map[string]bool{}
	for ci := range p.Cards {
		card := &p.Cards[ci]
		prefix := fmt.Sprintf("page.cards[%d]", ci)
		if lenient && strings.TrimSpace(card.ID) == "" {
			card.ID = fmt.Sprintf("card-%d", ci)
			warnings = append(warnings, fmt.Sprintf("%s.id missing; defaulted to %q", prefix, card.ID))
		}
		if strings.TrimSpace(card.ID) == "" {
			return warnings, fmt.Errorf("%s.id is required", prefix)
		}
		if seenCardIDs[card.ID] {
			return warnings, fmt.Errorf("%s.id %q is duplicated", prefix, card.ID)
		}
		seenCardIDs[card.ID] = true
		if err := checkT(prefix+".title", card.Title, false); err != nil {
			return warnings, err
		}
		if err := checkUserText(prefix+".meta", card.Meta, false); err != nil {
			return warnings, err
		}
		if len(card.Items) == 0 {
			return warnings, fmt.Errorf("%s.items must contain at least one item", prefix)
		}
		for ii := range card.Items {
			ip := fmt.Sprintf("%s.items[%d]", prefix, ii)
			if err := validateItemWithLenient(ip, &card.Items[ii], seenControlIDs, seenActionIDs, lenient, &warnings); err != nil {
				return warnings, err
			}
		}
	}
	return warnings, nil
}

// StringSliceValue normalizes a checklist control value ([]string or []any from JSON) into a clean []string copy.
func StringSliceValue(v any) ([]string, bool) {
	switch raw := v.(type) {
	case []string:
		out := make([]string, len(raw))
		copy(out, raw)
		return out, true
	case []any:
		out := make([]string, 0, len(raw))
		for _, elem := range raw {
			s, ok := elem.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	case nil:
		return []string{}, true
	default:
		return nil, false
	}
}

func extractItemDefaultValues(item UIItem, out map[string]any) {
	switch item.Kind {
	case KindSegmented, KindInput, KindFolder, KindSecret, KindSelect, KindSwitch:
		if item.ID != "" {
			out[item.ID] = item.Value
		}
	case KindChecklist:
		if item.ID != "" {
			if list, ok := StringSliceValue(item.Value); ok {
				out[item.ID] = list
			} else {
				out[item.ID] = []string{}
			}
		}
	case KindGroup:
		for _, child := range item.Fields {
			extractItemDefaultValues(child, out)
		}
	}
}

// ExtractDefaultValues collects current form control values keyed by control ID.
func (p *UIPage) ExtractDefaultValues() map[string]any {
	out := map[string]any{}
	for _, card := range p.Cards {
		for _, item := range card.Items {
			extractItemDefaultValues(item, out)
		}
	}
	return out
}

// CollectActionIDs returns all button IDs in header_actions and actions items.
func (p *UIPage) CollectActionIDs() []string {
	var ids []string
	for _, b := range p.HeaderActions {
		ids = append(ids, b.ID)
	}
	for _, card := range p.Cards {
		for _, item := range card.Items {
			if item.Kind == KindActions {
				for _, b := range item.Buttons {
					ids = append(ids, b.ID)
				}
			}
		}
	}
	return ids
}

func validateItem(prefix string, item UIItem, seenControls, seenActions map[string]bool) error {
	var ignored []string
	return validateItemWithLenient(prefix, &item, seenControls, seenActions, false, &ignored)
}

func checkTextWithLenient(field, val string, required, lenient bool, warnings *[]string) error {
	if required && strings.TrimSpace(val) == "" {
		return fmt.Errorf("%s is required", field)
	}
	if ContainsEmoji(val) {
		if lenient {
			*warnings = append(*warnings, fmt.Sprintf("%s contains emoji (allowed in local dev)", field))
			return nil
		}
		return fmt.Errorf("%s must not contain emoji (Ocean Paper rule)", field)
	}
	return nil
}

func validateItemWithLenient(prefix string, item *UIItem, seenControls, seenActions map[string]bool, lenient bool, warnings *[]string) error {
	checkT := func(field, val string, required bool) error {
		return checkTextWithLenient(field, val, required, lenient, warnings)
	}
	regCtrl := func(id, label string, optLabel bool) error {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%s.id is required", prefix)
		}
		if seenControls[id] {
			return fmt.Errorf("%s.id %q is duplicated on the page", prefix, id)
		}
		seenControls[id] = true
		return checkT(prefix+".label", label, !optLabel)
	}
	if item.Autosave != "" {
		switch item.Kind {
		case KindInput, KindSecret, KindSelect, KindSegmented, KindSwitch, KindChecklist, KindFolder:
		default:
			return fmt.Errorf("%s.autosave is only allowed on form controls", prefix)
		}
		if err := validateActionID(prefix+".autosave", item.Autosave); err != nil {
			return err
		}
	}
	if item.AddFolder && item.Kind != KindChecklist {
		return fmt.Errorf("%s.add_folder is only allowed on checklist", prefix)
	}
	if item.Icon != nil {
		if item.Kind != KindSwitch {
			return fmt.Errorf("%s.icon is only allowed on switch", prefix)
		}
		if err := validateUIIcon(prefix+".icon", *item.Icon); err != nil {
			return err
		}
	}
	if len(item.Icons) > 0 && item.Kind != KindIconStrip {
		return fmt.Errorf("%s.icons is only allowed on icon_strip", prefix)
	}
	if (item.Channel != "" || item.Status != "" || item.Tone != "" || item.Progress != nil || item.Tooltip != "") && item.Kind != KindProgress {
		return fmt.Errorf("%s progress fields (channel/status/tone/progress/tooltip) are only allowed on progress", prefix)
	}
	if item.VisibleWhen != nil {
		if strings.TrimSpace(item.VisibleWhen.ControlID) == "" {
			return fmt.Errorf("%s.visible_when.control_id is required", prefix)
		}
		if item.VisibleWhen.Equals == nil && len(item.VisibleWhen.In) == 0 {
			return fmt.Errorf("%s.visible_when requires equals or in", prefix)
		}
	}
	switch item.Layout {
	case "", "full", "stacked":
	default:
		return fmt.Errorf("%s.layout %q must be empty, full, or stacked", prefix, item.Layout)
	}

	switch item.Kind {
	case KindSegmented, KindSelect:
		if item.Kind == KindSegmented && item.Layout == "full" {
			if err := regCtrl(item.ID, item.Label, true); err != nil {
				return err
			}
		} else if err := regCtrl(item.ID, item.Label, false); err != nil {
			return err
		}
		if lenient && item.Value == nil && len(item.Options) > 0 {
			item.Value = item.Options[0].Value
		}
		strVal, ok := item.Value.(string)
		if !ok {
			return fmt.Errorf("%s.value must be a string", prefix)
		}
		minOpts := 2
		if item.Kind == KindSelect {
			minOpts = 1
		}
		if len(item.Options) < minOpts {
			return fmt.Errorf("%s.options must have at least %d option(s)", prefix, minOpts)
		}
		matched := false
		for oi, opt := range item.Options {
			if strings.TrimSpace(opt.Value) == "" {
				return fmt.Errorf("%s.options[%d].value is required", prefix, oi)
			}
			if err := checkUserText(fmt.Sprintf("%s.options[%d].label", prefix, oi), opt.Label, true); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.options[%d].tooltip", prefix, oi), opt.Tooltip, false); err != nil {
				return err
			}
			if err := validateStatusTone(fmt.Sprintf("%s.options[%d].tone", prefix, oi), opt.Tone); err != nil {
				return err
			}
			if opt.Channel != "" {
				if item.Kind != KindSegmented {
					return fmt.Errorf("%s.options[%d].channel is only allowed on segmented", prefix, oi)
				}
				if err := validateProgressChannel(fmt.Sprintf("%s.options[%d].channel", prefix, oi), opt.Channel); err != nil {
					return err
				}
			}
			if opt.Value == strVal {
				matched = true
			}
		}
		if !matched {
			if lenient && len(item.Options) > 0 {
				*warnings = append(*warnings, fmt.Sprintf("%s.value %q did not match any option; defaulted to %q", prefix, strVal, item.Options[0].Value))
				item.Value = item.Options[0].Value
			} else {
				return fmt.Errorf("%s.value %q does not match any option", prefix, strVal)
			}
		}
	case KindChecklist:
		if err := regCtrl(item.ID, item.Label, true); err != nil {
			return err
		}
		if _, ok := StringSliceValue(item.Value); !ok {
			return fmt.Errorf("%s.value must be an array of strings", prefix)
		}
		if err := checkT(prefix+".empty_text", item.EmptyText, false); err != nil {
			return err
		}
		seenOptValues := map[string]bool{}
		for oi, opt := range item.Options {
			op := fmt.Sprintf("%s.options[%d]", prefix, oi)
			if strings.TrimSpace(opt.Value) == "" {
				return fmt.Errorf("%s.value is required", op)
			}
			if seenOptValues[opt.Value] {
				return fmt.Errorf("%s.value %q is duplicated", op, opt.Value)
			}
			seenOptValues[opt.Value] = true
			if err := checkUserText(op+".label", opt.Label, true); err != nil {
				return err
			}
			if err := checkUserText(op+".detail", opt.Detail, false); err != nil {
				return err
			}
			if err := checkT(op+".badge", opt.Badge, false); err != nil {
				return err
			}
		}
	case KindGroup:
		if len(item.Fields) < 2 {
			return fmt.Errorf("%s.fields must contain at least 2 items", prefix)
		}
		for fi := range item.Fields {
			fp := fmt.Sprintf("%s.fields[%d]", prefix, fi)
			switch item.Fields[fi].Kind {
			case KindInput, KindSecret, KindSegmented, KindSelect, KindFolder, KindSwitch:
			default:
				return fmt.Errorf("%s.kind %q is not allowed inside group", fp, item.Fields[fi].Kind)
			}
			if err := validateItemWithLenient(fp, &item.Fields[fi], seenControls, seenActions, lenient, warnings); err != nil {
				return err
			}
		}
	case KindInput, KindFolder, KindSecret:
		if err := regCtrl(item.ID, item.Label, false); err != nil {
			return err
		}
		if lenient && item.Value == nil {
			item.Value = ""
		}
		if _, ok := item.Value.(string); !ok {
			return fmt.Errorf("%s.value must be a string", prefix)
		}
		if err := checkT(prefix+".placeholder", item.Placeholder, false); err != nil {
			return err
		}
	case KindSwitch:
		if err := regCtrl(item.ID, item.Label, false); err != nil {
			return err
		}
		if lenient {
			if b, ok := coerceStringBool(item.Value); ok {
				item.Value = b
			} else if item.Value == nil {
				item.Value = false
			}
		}
		if _, ok := item.Value.(bool); !ok {
			return fmt.Errorf("%s.value must be a boolean", prefix)
		}
	case KindActions:
		if len(item.Buttons) == 0 {
			return fmt.Errorf("%s.buttons must contain at least 1 button", prefix)
		}
		for bi := range item.Buttons {
			if lenient && strings.TrimSpace(string(item.Buttons[bi].Variant)) == "" {
				item.Buttons[bi].Variant = VariantSecondary
			}
			if err := validateButtonWithLenient(fmt.Sprintf("%s.buttons[%d]", prefix, bi), item.Buttons[bi], seenActions, lenient, warnings); err != nil {
				return err
			}
		}
	case KindKV:
		if len(item.Rows) == 0 {
			return fmt.Errorf("%s.rows must contain at least 1 row", prefix)
		}
		for ri, row := range item.Rows {
			if err := checkT(fmt.Sprintf("%s.rows[%d].label", prefix, ri), row.Label, true); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.rows[%d].value", prefix, ri), row.Value, true); err != nil {
				return err
			}
			if row.Icon != nil {
				if err := validateUIIcon(fmt.Sprintf("%s.rows[%d].icon", prefix, ri), *row.Icon); err != nil {
					return err
				}
			}
		}
	case KindIconStrip:
		if err := checkT(prefix+".label", item.Label, false); err != nil {
			return err
		}
		if err := checkT(prefix+".empty_text", item.EmptyText, false); err != nil {
			return err
		}
		if len(item.Icons) > maxIconStripIcons {
			return fmt.Errorf("%s.icons allows at most %d icons", prefix, maxIconStripIcons)
		}
		for ii, ic := range item.Icons {
			if err := validateUIIcon(fmt.Sprintf("%s.icons[%d]", prefix, ii), ic); err != nil {
				return err
			}
		}
	case KindMetrics:
		if len(item.Metrics) == 0 {
			return fmt.Errorf("%s.metrics must contain at least 1 metric", prefix)
		}
		for mi, m := range item.Metrics {
			if err := checkT(fmt.Sprintf("%s.metrics[%d].label", prefix, mi), m.Label, true); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.metrics[%d].value", prefix, mi), m.Value, true); err != nil {
				return err
			}
		}
	case KindTreemap:
		if item.Summary != nil {
			if err := checkT(prefix+".summary.total_label", item.Summary.TotalLabel, false); err != nil {
				return err
			}
			if err := checkUserText(prefix+".summary.total_value", item.Summary.TotalValue, true); err != nil {
				return err
			}
			if err := checkUserText(prefix+".summary.sub_text", item.Summary.SubText, false); err != nil {
				return err
			}
			for mi, m := range item.Summary.Metrics {
				if err := checkT(fmt.Sprintf("%s.summary.metrics[%d].label", prefix, mi), m.Label, true); err != nil {
					return err
				}
				if err := checkUserText(fmt.Sprintf("%s.summary.metrics[%d].value", prefix, mi), m.Value, true); err != nil {
					return err
				}
			}
		}
		if len(item.Tiles) == 0 {
			return fmt.Errorf("%s.tiles must contain at least 1 tile", prefix)
		}
		seenTileIDs := map[string]bool{}
		for ti, tile := range item.Tiles {
			tp := fmt.Sprintf("%s.tiles[%d]", prefix, ti)
			if strings.TrimSpace(tile.ID) == "" {
				return fmt.Errorf("%s.id is required", tp)
			}
			if seenTileIDs[tile.ID] {
				return fmt.Errorf("%s.id %q is duplicated", tp, tile.ID)
			}
			seenTileIDs[tile.ID] = true
			if err := checkT(tp+".label", tile.Label, true); err != nil {
				return err
			}
			if err := checkT(tp+".detail", tile.Detail, false); err != nil {
				return err
			}
			for ei, ent := range tile.Entries {
				ep := fmt.Sprintf("%s.entries[%d]", tp, ei)
				if err := checkUserText(ep+".name", ent.Name, true); err != nil {
					return err
				}
				if err := checkUserText(ep+".path", ent.Path, false); err != nil {
					return err
				}
			}
		}
	case KindPreview:
		if item.Preview == nil {
			return fmt.Errorf("%s.preview is required for kind \"preview\"", prefix)
		}
		pv := item.Preview
		switch pv.Variant {
		case "", "article", "cards", "diff", "plan":
		default:
			return fmt.Errorf("%s.preview.variant %q must be article, cards, diff, or plan", prefix, pv.Variant)
		}
		switch pv.Palette {
		case "", "ocean", "paper", "ink", "warm":
		default:
			return fmt.Errorf("%s.preview.palette %q must be ocean, paper, ink, or warm", prefix, pv.Palette)
		}
		if err := checkUserText(prefix+".preview.title", pv.Title, true); err != nil {
			return err
		}
		if err := checkUserText(prefix+".preview.subtitle", pv.Subtitle, false); err != nil {
			return err
		}
		if err := checkT(prefix+".preview.badge", pv.Badge, false); err != nil {
			return err
		}
		if err := checkUserText(prefix+".preview.before", pv.Before, false); err != nil {
			return err
		}
		if err := checkUserText(prefix+".preview.after", pv.After, false); err != nil {
			return err
		}
		if err := checkUserText(prefix+".preview.body", pv.Body, false); err != nil {
			return err
		}
		for ci, c := range pv.Cards {
			cp := fmt.Sprintf("%s.preview.cards[%d]", prefix, ci)
			if err := checkT(cp+".badge", c.Badge, false); err != nil {
				return err
			}
			if err := checkUserText(cp+".title", c.Title, true); err != nil {
				return err
			}
			if err := checkUserText(cp+".body", c.Body, false); err != nil {
				return err
			}
		}
	case KindLogList:
		if err := checkT(prefix+".empty_text", item.EmptyText, !lenient); err != nil {
			return err
		}
		switch item.Variant {
		case "", "list", "timeline":
		default:
			return fmt.Errorf("%s.variant %q is unsupported for log_list", prefix, item.Variant)
		}
		for ei, e := range item.Entries {
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].title", prefix, ei), e.Title, true); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].sub_text", prefix, ei), e.SubText, false); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].time", prefix, ei), e.Time, false); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].status", prefix, ei), e.Status, false); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].tooltip", prefix, ei), e.Tooltip, false); err != nil {
				return err
			}
			switch e.Kind {
			case "", "event", "span":
			default:
				return fmt.Errorf("%s.entries[%d].kind %q is unsupported", prefix, ei, e.Kind)
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].badge", prefix, ei), e.Badge, false); err != nil {
				return err
			}
			if err := checkUserText(fmt.Sprintf("%s.entries[%d].span", prefix, ei), e.Span, false); err != nil {
				return err
			}
			if len(e.Tags) > 24 {
				return fmt.Errorf("%s.entries[%d].tags exceeds 24 items", prefix, ei)
			}
			for ti, tag := range e.Tags {
				if err := checkUserText(fmt.Sprintf("%s.entries[%d].tags[%d]", prefix, ei, ti), tag, true); err != nil {
					return err
				}
			}
			if len(e.Details) > 64 {
				return fmt.Errorf("%s.entries[%d].details exceeds 64 items", prefix, ei)
			}
			for di, det := range e.Details {
				if err := checkUserText(fmt.Sprintf("%s.entries[%d].details[%d]", prefix, ei, di), det, true); err != nil {
					return err
				}
			}
			if e.ActionID != "" && (strings.TrimSpace(e.ActionID) == "" || len(e.ActionID) > 128 || (!lenient && ContainsEmoji(e.ActionID))) {
				return fmt.Errorf("%s.entries[%d].action_id is invalid", prefix, ei)
			}
			if len(e.CopyText) > 16*1024 || !utf8.ValidString(e.CopyText) {
				return fmt.Errorf("%s.entries[%d].copy_text is invalid", prefix, ei)
			}
			if len(e.MediaURL) > 16*1024 || !utf8.ValidString(e.MediaURL) {
				return fmt.Errorf("%s.entries[%d].media_url is invalid", prefix, ei)
			}
			if len(e.FileName) > 512 || !utf8.ValidString(e.FileName) {
				return fmt.Errorf("%s.entries[%d].file_name is invalid", prefix, ei)
			}
		}
	case KindProgress:
		if strings.TrimSpace(item.Label) == "" && strings.TrimSpace(item.Status) == "" {
			return fmt.Errorf("%s requires label or status", prefix)
		}
		if err := checkT(prefix+".label", item.Label, false); err != nil {
			return err
		}
		if err := checkUserText(prefix+".status", item.Status, false); err != nil {
			return err
		}
		if err := checkUserText(prefix+".tooltip", item.Tooltip, false); err != nil {
			return err
		}
		if err := validateStatusTone(prefix+".tone", item.Tone); err != nil {
			return err
		}
		if item.Channel != "" {
			if err := validateProgressChannel(prefix+".channel", item.Channel); err != nil {
				return err
			}
		}
		if item.Progress != nil && !(*item.Progress >= 0 && *item.Progress <= 1) {
			return fmt.Errorf("%s.progress must be between 0 and 1, got %v", prefix, *item.Progress)
		}
	default:
		return fmt.Errorf("%s.kind %q is unsupported", prefix, item.Kind)
	}
	return nil
}

func validateStatusTone(field, tone string) error {
	switch strings.ToLower(strings.TrimSpace(tone)) {
	case "", "accent", "info", "success", "warning", "warn", "danger", "error":
		return nil
	default:
		return fmt.Errorf("%s %q is unsupported", field, tone)
	}
}

func validateProgressChannel(field, channel string) error {
	if len(channel) > 64 {
		return fmt.Errorf("%s is too long", field)
	}
	for _, r := range channel {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return fmt.Errorf("%s %q must use lowercase letters, digits, '-' or '_'", field, channel)
		}
	}
	return nil
}

func registerControl(prefix, id, label string, seen map[string]bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s.id is required", prefix)
	}
	if seen[id] {
		return fmt.Errorf("%s.id %q is duplicated on the page", prefix, id)
	}
	seen[id] = true
	return checkText(prefix+".label", label, true)
}

func registerControlOptionalLabel(prefix, id, label string, seen map[string]bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s.id is required", prefix)
	}
	if seen[id] {
		return fmt.Errorf("%s.id %q is duplicated on the page", prefix, id)
	}
	seen[id] = true
	return checkText(prefix+".label", label, false)
}

func validateActionID(field, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}

func validateButton(prefix string, b UIButton, seen map[string]bool) error {
	var ignored []string
	return validateButtonWithLenient(prefix, b, seen, false, &ignored)
}

func validateButtonWithLenient(prefix string, b UIButton, seen map[string]bool, lenient bool, warnings *[]string) error {
	if err := validateActionID(prefix+".id", b.ID); err != nil {
		return err
	}
	if seen[b.ID] {
		return fmt.Errorf("%s.id %q is duplicated", prefix, b.ID)
	}
	seen[b.ID] = true
	if err := checkTextWithLenient(prefix+".label", b.Label, true, lenient, warnings); err != nil {
		return err
	}
	if err := checkTextWithLenient(prefix+".busy_label", b.BusyLabel, false, lenient, warnings); err != nil {
		return err
	}
	if err := checkTextWithLenient(prefix+".success_label", b.SuccessLabel, false, lenient, warnings); err != nil {
		return err
	}
	if err := checkTextWithLenient(prefix+".error_label", b.ErrorLabel, false, lenient, warnings); err != nil {
		return err
	}
	if err := checkTextWithLenient(prefix+".retry_label", b.RetryLabel, false, lenient, warnings); err != nil {
		return err
	}
	if b.Icon != nil {
		if err := validateUIIcon(prefix+".icon", *b.Icon); err != nil {
			return err
		}
	}
	switch b.Variant {
	case VariantPrimary, VariantSecondary, VariantDanger, VariantLink:
		return nil
	default:
		return fmt.Errorf("%s.variant %q must be primary, secondary, danger, or link", prefix, b.Variant)
	}
}

func checkText(field, val string, required bool) error {
	if required && strings.TrimSpace(val) == "" {
		return fmt.Errorf("%s is required", field)
	}
	if ContainsEmoji(val) {
		return fmt.Errorf("%s must not contain emoji (Ocean Paper rule)", field)
	}
	return nil
}

// checkUserText validates dynamic values that may reflect user note titles, body excerpts, or folder names.
func checkUserText(field, val string, required bool) error {
	if required && strings.TrimSpace(val) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}

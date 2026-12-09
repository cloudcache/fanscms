package content

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type VisualEditorFieldRef struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Type   string `json:"type"`
}

type VisualEditorComponent struct {
	ID             string                 `json:"id"`
	Kind           string                 `json:"kind"`
	Editor         string                 `json:"editor"`
	Enabled        bool                   `json:"enabled"`
	Editable       bool                   `json:"editable"`
	SourceLayer    string                 `json:"source_layer"`
	SourcePath     string                 `json:"source_path,omitempty"`
	Fields         []VisualEditorFieldRef `json:"fields"`
	PaidBlockCount int                    `json:"paid_block_count,omitempty"`
	Metadata       map[string]interface{} `json:"metadata,omitempty"`
}

type VisualEditorBlock struct {
	ID       string                 `json:"id"`
	Kind     string                 `json:"kind"`
	Order    int                    `json:"order"`
	Label    string                 `json:"label"`
	Editable bool                   `json:"editable"`
	Marker   string                 `json:"marker,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

type VisualEditorContentProfile struct {
	ContentID           string                  `json:"content_id"`
	WorkspaceRevisionID *uint64                 `json:"workspace_revision_id,omitempty"`
	LogicalPath         string                  `json:"logical_path,omitempty"`
	BundleKind          string                  `json:"bundle_kind,omitempty"`
	SectionPath         string                  `json:"section_path,omitempty"`
	Layout              string                  `json:"layout,omitempty"`
	RoutePath           string                  `json:"route_path,omitempty"`
	Components          []VisualEditorComponent `json:"components"`
	Blocks              []VisualEditorBlock     `json:"blocks,omitempty"`
}

type VisualEditorBlockOperation struct {
	Action    string                 `json:"action"`
	BlockID   string                 `json:"block_id"`
	Direction string                 `json:"direction"`
	Fields    map[string]interface{} `json:"fields,omitempty"`
}

var (
	visualEditorPaidMarkerRE = regexp.MustCompile(`(?is)(<cms-paid-start\b[^>]*>\s*</cms-paid-start>|<!--\s*paid(?:_once)?(?:\s+[^>]*)?-->)`)
	visualEditorHeadingRE    = regexp.MustCompile(`^(#{2,6})\s+(.+?)\s*$`)
	visualEditorTierRE       = regexp.MustCompile(`tier\s*=\s*["']?([^\s"'>]+)`)
	visualEditorPaidOpenRE   = regexp.MustCompile(`(?is)<cms-paid-start\b[^>]*>\s*</cms-paid-start>|<!--\s*paid(?:_once)?(?:\s+[^>]*)?-->`)
)

func BuildVisualEditorContentProfile(content *Content, markdown string) VisualEditorContentProfile {
	profile := VisualEditorContentProfile{
		Components: []VisualEditorComponent{},
	}
	if content == nil {
		return profile
	}
	profile.ContentID = content.UUID
	profile.WorkspaceRevisionID = content.WorkspaceRevisionID
	profile.Layout = strings.TrimSpace(content.Layout)
	if content.LogicalPath != nil {
		profile.LogicalPath = strings.TrimSpace(*content.LogicalPath)
	}
	if content.BundleKind != nil {
		profile.BundleKind = strings.TrimSpace(*content.BundleKind)
	}
	if content.SectionPath != nil {
		profile.SectionPath = strings.TrimSpace(*content.SectionPath)
	}
	profile.RoutePath = visualEditorRoutePath(content)

	meta := map[string]interface{}{}
	if content.MetaJSON != nil && strings.TrimSpace(*content.MetaJSON) != "" {
		_ = json.Unmarshal([]byte(*content.MetaJSON), &meta)
	}

	heroEnabled := content.CoverImageURL != nil && strings.TrimSpace(*content.CoverImageURL) != ""
	if !heroEnabled {
		heroEnabled = hasTruthyVisualMeta(meta, "hero", "hero_image", "hero_layout")
	}
	profile.Components = append(profile.Components, VisualEditorComponent{
		ID:          "hero",
		Kind:        "hero",
		Editor:      "front_matter",
		Enabled:     heroEnabled,
		Editable:    true,
		SourceLayer: "overlay_content_front_matter",
		Fields: []VisualEditorFieldRef{
			{Name: "cover_image_url", Source: "content.cover_image_url", Type: "image"},
			{Name: "hero", Source: "content.meta_json.hero", Type: "string"},
			{Name: "hero_image", Source: "content.meta_json.hero_image", Type: "image"},
			{Name: "hero_layout", Source: "content.meta_json.hero_layout", Type: "string"},
		},
		Metadata: map[string]interface{}{
			"current_cover_image": stringPtrValue(content.CoverImageURL),
		},
	})

	showTOC := hasBoolVisualMeta(meta, "show_toc")
	profile.Components = append(profile.Components, VisualEditorComponent{
		ID:          "toc",
		Kind:        "toc",
		Editor:      "front_matter",
		Enabled:     showTOC,
		Editable:    true,
		SourceLayer: "overlay_content_front_matter",
		Fields: []VisualEditorFieldRef{
			{Name: "show_toc", Source: "content.meta_json.show_toc", Type: "boolean"},
		},
	})

	paidBlocks := countVisualPaidBlocks(markdown)
	profile.Components = append(profile.Components, VisualEditorComponent{
		ID:             "article_blocks",
		Kind:           "article_blocks",
		Editor:         "markdown",
		Enabled:        true,
		Editable:       true,
		SourceLayer:    "overlay_content_markdown",
		PaidBlockCount: paidBlocks,
		Fields: []VisualEditorFieldRef{
			{Name: "markdown", Source: "content.markdown", Type: "markdown"},
		},
		Metadata: map[string]interface{}{
			"has_paid_blocks": paidBlocks > 0,
		},
	})

	gateEnabled := strings.TrimSpace(content.Visibility) != "" && strings.TrimSpace(content.Visibility) != "public"
	profile.Components = append(profile.Components, VisualEditorComponent{
		ID:          "access_gate",
		Kind:        "cta",
		Editor:      "access_contract",
		Enabled:     gateEnabled,
		Editable:    true,
		SourceLayer: "overlay_access_contract",
		Fields: []VisualEditorFieldRef{
			{Name: "visibility", Source: "content.visibility", Type: "string"},
			{Name: "access_policy", Source: "content.access_policy", Type: "json"},
			{Name: "pricing_rule", Source: "content.pricing_rule", Type: "json"},
		},
		Metadata: map[string]interface{}{
			"visibility": content.Visibility,
		},
	})

	profile.Blocks = buildVisualEditorBlocks(markdown)

	return profile
}

func visualEditorRoutePath(content *Content) string {
	if content == nil {
		return ""
	}
	if content.LogicalPath != nil {
		logical := filepath.ToSlash(strings.TrimSpace(*content.LogicalPath))
		logical = strings.TrimPrefix(logical, "content/")
		logical = strings.TrimPrefix(logical, "/")
		if logical != "" {
			logical = strings.TrimSuffix(logical, "/index.md")
			logical = strings.TrimSuffix(logical, "/_index.md")
			logical = strings.TrimSuffix(logical, ".md")
			logical = strings.TrimSuffix(logical, ".markdown")
			if logical == "" {
				return "/"
			}
			return "/" + strings.Trim(logical, "/") + "/"
		}
	}
	slug := strings.TrimSpace(content.Slug)
	if slug == "" {
		return "/"
	}
	return "/" + strings.Trim(slug, "/") + "/"
}

func hasTruthyVisualMeta(meta map[string]interface{}, keys ...string) bool {
	for _, key := range keys {
		v, ok := meta[key]
		if !ok {
			continue
		}
		switch value := v.(type) {
		case bool:
			if value {
				return true
			}
		case string:
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	return false
}

func hasBoolVisualMeta(meta map[string]interface{}, key string) bool {
	v, ok := meta[key]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	return ok && b
}

func countVisualPaidBlocks(markdown string) int {
	if strings.TrimSpace(markdown) == "" {
		return 0
	}
	return len(visualEditorPaidMarkerRE.FindAllStringIndex(markdown, -1))
}

type visualPaidBlockRegion struct {
	ID       string
	Mode     string
	Tier     string
	Marker   string
	Start    int
	End      int
	Inner    string
	OpenTag  string
	CloseTag string
}

type visualHeadingRegion struct {
	ID     string
	Level  int
	Label  string
	Marker string
	Start  int
	End    int
}

type visualShortcodeRegion struct {
	ID       string
	Name     string
	Label    string
	Marker   string
	Start    int
	End      int
	OpenTag  string
	CloseTag string
	Inner    string
	HasInner bool
	Args     map[string]string
	Metadata map[string]interface{}
}

type visualTableRegion struct {
	ID     string
	Label  string
	Marker string
	Start  int
	End    int
	Inner  string
}

type visualParagraphRegion struct {
	ID     string
	Label  string
	Marker string
	Start  int
	End    int
	Inner  string
}

type visualEditorBlockCandidate struct {
	Start int
	Block VisualEditorBlock
}

var (
	visualEditorShortcodeSelfRE    = regexp.MustCompile(`\{\{<\s*(figure|video|youtube|bilibili|button|divider|embed)\b([^}]*)/?>}}`)
	visualEditorShortcodeOpenRE    = regexp.MustCompile(`\{\{<\s*(callout|gallery|details|codeblock)\b([^}]*)>}}`)
	visualEditorShortcodeCloseTmpl = `{{< /%s >}}`
	visualEditorShortcodeArgRE     = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

func parseVisualPaidBlockRegions(markdown string) []visualPaidBlockRegion {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	regions := make([]visualPaidBlockRegion, 0, 4)
	matches := visualEditorPaidOpenRE.FindAllStringIndex(markdown, -1)
	if len(matches) == 0 {
		return nil
	}
	for idx, loc := range matches {
		start, openEnd := loc[0], loc[1]
		openTag := markdown[start:openEnd]
		mode := "paid"
		if strings.Contains(openTag, "paid_once") {
			mode = "paid_once"
		}
		tier := ""
		if tierMatch := visualEditorTierRE.FindStringSubmatch(openTag); len(tierMatch) == 2 {
			tier = strings.TrimSpace(tierMatch[1])
		}
		closeTag := "<!-- /paid -->"
		if strings.HasPrefix(strings.TrimSpace(openTag), "<cms-paid-start") {
			closeTag = "<cms-paid-end type=\"paid\"></cms-paid-end>"
			if mode == "paid_once" {
				closeTag = "<cms-paid-end type=\"paid_once\"></cms-paid-end>"
			}
		} else if mode == "paid_once" {
			closeTag = "<!-- /paid_once -->"
		}
		closeIdx := strings.Index(markdown[openEnd:], closeTag)
		if closeIdx < 0 {
			if strings.HasPrefix(strings.TrimSpace(openTag), "<cms-paid-start") {
				closeRE := regexp.MustCompile(`(?is)<cms-paid-end\b[^>]*>\s*</cms-paid-end>`)
				if closeLoc := closeRE.FindStringIndex(markdown[openEnd:]); closeLoc != nil {
					closeIdx = closeLoc[0]
					closeTag = markdown[openEnd+closeLoc[0] : openEnd+closeLoc[1]]
				}
			}
			if closeIdx < 0 {
				continue
			}
		}
		absoluteCloseStart := openEnd + closeIdx
		absoluteEnd := absoluteCloseStart + len(closeTag)
		regions = append(regions, visualPaidBlockRegion{
			ID:       fmt.Sprintf("paid-block-%d", idx+1),
			Mode:     mode,
			Tier:     tier,
			Marker:   openTag,
			Start:    start,
			End:      absoluteEnd,
			Inner:    strings.Trim(markdown[openEnd:absoluteCloseStart], "\n"),
			OpenTag:  openTag,
			CloseTag: closeTag,
		})
	}
	return regions
}

func parseVisualHeadingRegions(markdown string) []visualHeadingRegion {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	type headingLine struct {
		level  int
		label  string
		marker string
		start  int
		end    int
	}
	lines := strings.SplitAfter(markdown, "\n")
	offset := 0
	headings := make([]headingLine, 0, 8)
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\n")
		trimmed := strings.TrimSpace(line)
		if match := visualEditorHeadingRE.FindStringSubmatch(trimmed); len(match) == 3 {
			headings = append(headings, headingLine{
				level:  len(match[1]),
				label:  strings.TrimSpace(match[2]),
				marker: trimmed,
				start:  offset,
				end:    offset + len(raw),
			})
		}
		offset += len(raw)
	}
	if len(headings) == 0 {
		return nil
	}
	regions := make([]visualHeadingRegion, 0, len(headings))
	for idx, heading := range headings {
		regionEnd := len(markdown)
		for nextIdx := idx + 1; nextIdx < len(headings); nextIdx++ {
			if headings[nextIdx].level <= heading.level {
				regionEnd = headings[nextIdx].start
				break
			}
		}
		regions = append(regions, visualHeadingRegion{
			ID:     fmt.Sprintf("heading-%d", idx+1),
			Level:  heading.level,
			Label:  heading.label,
			Marker: heading.marker,
			Start:  heading.start,
			End:    regionEnd,
		})
	}
	return regions
}

func isVisualTableContentLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && strings.Contains(trimmed, "|")
}

func isVisualTableSeparatorLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || !strings.Contains(trimmed, "|") {
		return false
	}
	cells := strings.Split(trimmed, "|")
	valid := 0
	for _, raw := range cells {
		cell := strings.TrimSpace(raw)
		if cell == "" {
			continue
		}
		if strings.Trim(cell, "-:") == "" && strings.Contains(cell, "-") {
			valid++
			continue
		}
		return false
	}
	return valid > 0
}

func parseVisualTableRegions(markdown string) []visualTableRegion {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	lines := strings.SplitAfter(markdown, "\n")
	offset := 0
	regions := make([]visualTableRegion, 0, 4)
	for i := 0; i < len(lines)-1; i++ {
		line := strings.TrimRight(lines[i], "\n")
		next := strings.TrimRight(lines[i+1], "\n")
		if !isVisualTableContentLine(line) || !isVisualTableSeparatorLine(next) {
			offset += len(lines[i])
			continue
		}
		start := offset
		end := offset + len(lines[i]) + len(lines[i+1])
		j := i + 2
		for ; j < len(lines); j++ {
			candidate := strings.TrimRight(lines[j], "\n")
			if !isVisualTableContentLine(candidate) {
				break
			}
			end += len(lines[j])
		}
		inner := strings.TrimRight(markdown[start:end], "\n")
		label := fmt.Sprintf("表格块 %d", len(regions)+1)
		header := strings.TrimSpace(strings.Trim(line, "| "))
		if header != "" {
			label = fmt.Sprintf("表格块: %s", header)
		}
		regions = append(regions, visualTableRegion{
			ID:     fmt.Sprintf("table-%d", len(regions)+1),
			Label:  label,
			Marker: strings.TrimSpace(line),
			Start:  start,
			End:    end,
			Inner:  inner,
		})
		for ; i < j-1; i++ {
			offset += len(lines[i])
		}
	}
	return regions
}

func isOffsetInsideRegions(offset int, regions [][2]int) bool {
	for _, region := range regions {
		if offset >= region[0] && offset < region[1] {
			return true
		}
	}
	return false
}

func parseVisualParagraphRegions(markdown string) []visualParagraphRegion {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	exclusions := make([][2]int, 0, 16)
	for _, region := range parseVisualPaidBlockRegions(markdown) {
		exclusions = append(exclusions, [2]int{region.Start, region.End})
	}
	for _, region := range parseVisualShortcodeRegions(markdown) {
		exclusions = append(exclusions, [2]int{region.Start, region.End})
	}
	for _, region := range parseVisualTableRegions(markdown) {
		exclusions = append(exclusions, [2]int{region.Start, region.End})
	}

	lines := strings.SplitAfter(markdown, "\n")
	type paragraphLine struct {
		start int
		end   int
		text  string
	}
	regions := make([]visualParagraphRegion, 0, 8)
	current := make([]paragraphLine, 0, 4)
	flush := func() {
		if len(current) == 0 {
			return
		}
		start := current[0].start
		end := current[len(current)-1].end
		parts := make([]string, 0, len(current))
		for _, line := range current {
			parts = append(parts, line.text)
		}
		inner := strings.Trim(strings.Join(parts, "\n"), "\n")
		if strings.TrimSpace(inner) == "" {
			current = current[:0]
			return
		}
		label := fmt.Sprintf("正文块 %d", len(regions)+1)
		marker := strings.TrimSpace(current[0].text)
		if marker != "" {
			label = fmt.Sprintf("正文块: %s", marker)
		}
		regions = append(regions, visualParagraphRegion{
			ID:     fmt.Sprintf("paragraph-%d", len(regions)+1),
			Label:  label,
			Marker: marker,
			Start:  start,
			End:    end,
			Inner:  inner,
		})
		current = current[:0]
	}

	offset := 0
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\n")
		trimmed := strings.TrimSpace(line)
		lineStart := offset
		lineEnd := offset + len(raw)
		offset = lineEnd

		if trimmed == "" {
			flush()
			continue
		}
		if isOffsetInsideRegions(lineStart, exclusions) {
			flush()
			continue
		}
		if match := visualEditorHeadingRE.FindStringSubmatch(trimmed); len(match) == 3 {
			flush()
			continue
		}
		current = append(current, paragraphLine{
			start: lineStart,
			end:   lineEnd,
			text:  line,
		})
	}
	flush()
	return regions
}

func parseVisualShortcodeArgs(raw string) map[string]string {
	args := map[string]string{}
	for _, match := range visualEditorShortcodeArgRE.FindAllStringSubmatch(raw, -1) {
		value := match[2]
		if value == "" {
			value = match[3]
		}
		if value == "" {
			value = match[4]
		}
		args[strings.TrimSpace(match[1])] = strings.TrimSpace(value)
	}
	return args
}

func buildVisualShortcodeLabel(name string, args map[string]string) string {
	switch name {
	case "callout":
		if title := strings.TrimSpace(args["title"]); title != "" {
			return fmt.Sprintf("提示块: %s", title)
		}
		if typ := strings.TrimSpace(args["type"]); typ != "" {
			return fmt.Sprintf("提示块: %s", typ)
		}
		return "提示块"
	case "embed":
		if title := strings.TrimSpace(args["title"]); title != "" {
			return fmt.Sprintf("嵌入块: %s", title)
		}
		if url := strings.TrimSpace(args["url"]); url != "" {
			return fmt.Sprintf("嵌入块: %s", url)
		}
		return "嵌入块"
	case "figure":
		if caption := strings.TrimSpace(args["caption"]); caption != "" {
			return fmt.Sprintf("图片块: %s", caption)
		}
		if src := strings.TrimSpace(args["src"]); src != "" {
			return fmt.Sprintf("图片块: %s", src)
		}
		return "图片块"
	case "video", "youtube", "bilibili":
		if id := strings.TrimSpace(args["id"]); id != "" {
			return fmt.Sprintf("视频块: %s", id)
		}
		if src := strings.TrimSpace(args["src"]); src != "" {
			return fmt.Sprintf("视频块: %s", src)
		}
		return "视频块"
	case "gallery":
		if cols := strings.TrimSpace(args["columns"]); cols != "" {
			return fmt.Sprintf("画廊块: %s 列", cols)
		}
		return "画廊块"
	case "details":
		if summary := strings.TrimSpace(args["summary"]); summary != "" {
			return fmt.Sprintf("折叠块: %s", summary)
		}
		return "折叠块"
	case "codeblock":
		if title := strings.TrimSpace(args["title"]); title != "" {
			return fmt.Sprintf("代码块: %s", title)
		}
		if lang := strings.TrimSpace(args["lang"]); lang != "" {
			return fmt.Sprintf("代码块: %s", lang)
		}
		return "代码块"
	case "button":
		if text := strings.TrimSpace(args["text"]); text != "" {
			return fmt.Sprintf("按钮块: %s", text)
		}
		return "按钮块"
	case "divider":
		return "分隔块"
	default:
		return fmt.Sprintf("短代码块: %s", name)
	}
}

func parseVisualShortcodeRegions(markdown string) []visualShortcodeRegion {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	regions := make([]visualShortcodeRegion, 0, 8)
	shortcodeIndex := 0

	selfMatches := visualEditorShortcodeSelfRE.FindAllStringSubmatchIndex(markdown, -1)
	for _, match := range selfMatches {
		if len(match) < 6 {
			continue
		}
		shortcodeIndex++
		start, end := match[0], match[1]
		name := strings.TrimSpace(markdown[match[2]:match[3]])
		argRaw := strings.TrimSpace(markdown[match[4]:match[5]])
		args := parseVisualShortcodeArgs(argRaw)
		metadata := map[string]interface{}{"name": name}
		for key, value := range args {
			metadata[key] = value
		}
		regions = append(regions, visualShortcodeRegion{
			ID:       fmt.Sprintf("shortcode-%d", shortcodeIndex),
			Name:     name,
			Label:    buildVisualShortcodeLabel(name, args),
			Marker:   markdown[start:end],
			Start:    start,
			End:      end,
			OpenTag:  markdown[start:end],
			HasInner: false,
			Args:     args,
			Metadata: metadata,
		})
	}

	openMatches := visualEditorShortcodeOpenRE.FindAllStringSubmatchIndex(markdown, -1)
	for _, match := range openMatches {
		if len(match) < 6 {
			continue
		}
		shortcodeIndex++
		start, openEnd := match[0], match[1]
		name := strings.TrimSpace(markdown[match[2]:match[3]])
		argRaw := strings.TrimSpace(markdown[match[4]:match[5]])
		closeTag := fmt.Sprintf(visualEditorShortcodeCloseTmpl, name)
		closeRel := strings.Index(markdown[openEnd:], closeTag)
		if closeRel < 0 {
			continue
		}
		end := openEnd + closeRel + len(closeTag)
		args := parseVisualShortcodeArgs(argRaw)
		metadata := map[string]interface{}{"name": name}
		for key, value := range args {
			metadata[key] = value
		}
		regions = append(regions, visualShortcodeRegion{
			ID:       fmt.Sprintf("shortcode-%d", shortcodeIndex),
			Name:     name,
			Label:    buildVisualShortcodeLabel(name, args),
			Marker:   markdown[start:openEnd],
			Start:    start,
			End:      end,
			OpenTag:  markdown[start:openEnd],
			CloseTag: closeTag,
			Inner:    markdown[openEnd : openEnd+closeRel],
			HasInner: true,
			Args:     args,
			Metadata: metadata,
		})
	}

	if len(regions) == 0 {
		return nil
	}
	sort.SliceStable(regions, func(i, j int) bool {
		if regions[i].Start == regions[j].Start {
			return regions[i].End < regions[j].End
		}
		return regions[i].Start < regions[j].Start
	})
	for idx := range regions {
		regions[idx].ID = fmt.Sprintf("shortcode-%d", idx+1)
	}
	return regions
}

func stringifyVisualShortcodeField(v interface{}) string {
	switch value := v.(type) {
	case string:
		return strings.TrimSpace(value)
	case fmt.Stringer:
		return strings.TrimSpace(value.String())
	case float64:
		return strings.TrimSpace(strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", value), "0"), "."))
	case int:
		return fmt.Sprintf("%d", value)
	case int64:
		return fmt.Sprintf("%d", value)
	case uint64:
		return fmt.Sprintf("%d", value)
	default:
		return ""
	}
}

func applyVisualShortcodeUpdate(region visualShortcodeRegion, fields map[string]interface{}) string {
	if len(fields) == 0 {
		return ""
	}
	args := map[string]string{}
	inner := region.Inner
	for key, value := range region.Args {
		args[key] = value
	}
	for key, raw := range fields {
		if key == "inner" {
			if region.HasInner {
				inner = stringifyVisualShortcodeField(raw)
			}
			continue
		}
		value := stringifyVisualShortcodeField(raw)
		if value == "" {
			delete(args, key)
			continue
		}
		args[key] = value
	}
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	builder.WriteString("{{< ")
	builder.WriteString(region.Name)
	for _, key := range keys {
		builder.WriteByte(' ')
		builder.WriteString(key)
		builder.WriteString(`="`)
		builder.WriteString(strings.ReplaceAll(args[key], `"`, `\"`))
		builder.WriteString(`"`)
	}
	builder.WriteString(" >}}")
	if !region.HasInner {
		return builder.String()
	}
	normalizedInner := inner
	if strings.TrimSpace(normalizedInner) != "" {
		normalizedInner = "\n" + strings.Trim(normalizedInner, "\n") + "\n"
	}
	return builder.String() + normalizedInner + region.CloseTag
}

func applyVisualHeadingUpdate(region visualHeadingRegion, fields map[string]interface{}) string {
	title := stringifyVisualShortcodeField(fields["title"])
	if title == "" {
		title = stringifyVisualShortcodeField(fields["text"])
	}
	level := region.Level
	if rawLevel := stringifyVisualShortcodeField(fields["level"]); rawLevel != "" {
		switch strings.TrimSpace(rawLevel) {
		case "2":
			level = 2
		case "3":
			level = 3
		case "4":
			level = 4
		case "5":
			level = 5
		case "6":
			level = 6
		}
	}
	if title == "" {
		title = region.Label
	}
	if title == region.Label && level == region.Level {
		return ""
	}
	levelPrefix := strings.Repeat("#", level)
	replacement := fmt.Sprintf("%s %s", levelPrefix, strings.TrimSpace(title))
	return replacement
}

func applyVisualPaidBlockUpdate(region visualPaidBlockRegion, fields map[string]interface{}) string {
	mode := strings.TrimSpace(stringifyVisualShortcodeField(fields["mode"]))
	if mode == "" {
		mode = region.Mode
	}
	if mode != "paid" && mode != "paid_once" {
		mode = region.Mode
	}

	tier := strings.TrimSpace(stringifyVisualShortcodeField(fields["tier"]))
	if tier == "" {
		tier = region.Tier
	}
	if mode == "paid_once" {
		tier = ""
	}

	inner := region.Inner
	if raw, ok := fields["inner"]; ok {
		inner = stringifyVisualShortcodeField(raw)
	}

	openTag := "<!-- paid -->"
	if mode == "paid_once" {
		openTag = "<!-- paid_once -->"
	} else if tier != "" {
		openTag = fmt.Sprintf("<!-- paid tier=%s -->", tier)
	}
	closeTag := "<!-- /paid -->"
	if mode == "paid_once" {
		closeTag = "<!-- /paid_once -->"
	}
	if strings.HasPrefix(strings.TrimSpace(region.OpenTag), "<cms-paid-start") {
		openTag = `<cms-paid-start type="paid"></cms-paid-start>`
		closeTag = `<cms-paid-end type="paid"></cms-paid-end>`
		if mode == "paid_once" {
			openTag = `<cms-paid-start type="paid_once"></cms-paid-start>`
			closeTag = `<cms-paid-end type="paid_once"></cms-paid-end>`
		} else if tier != "" {
			openTag = fmt.Sprintf(`<cms-paid-start type="paid" tier="%s"></cms-paid-start>`, strings.ReplaceAll(tier, `"`, `\"`))
		}
	}

	normalizedInner := inner
	if strings.TrimSpace(normalizedInner) != "" {
		normalizedInner = "\n" + strings.Trim(normalizedInner, "\n") + "\n"
	}
	return openTag + normalizedInner + closeTag
}

func applyVisualTableUpdate(region visualTableRegion, fields map[string]interface{}) string {
	inner := stringifyVisualShortcodeField(fields["inner"])
	if inner == "" {
		inner = region.Inner
	}
	normalized := strings.Trim(inner, "\n")
	if normalized == "" {
		return ""
	}
	return normalized + "\n"
}

func applyVisualParagraphUpdate(region visualParagraphRegion, fields map[string]interface{}) string {
	inner := stringifyVisualShortcodeField(fields["inner"])
	if inner == "" {
		inner = region.Inner
	}
	normalized := strings.Trim(inner, "\n")
	if normalized == "" {
		return ""
	}
	return normalized + "\n"
}

func buildVisualEditorBlocks(markdown string) []VisualEditorBlock {
	if strings.TrimSpace(markdown) == "" {
		return nil
	}
	candidates := make([]visualEditorBlockCandidate, 0, 16)
	for _, heading := range parseVisualHeadingRegions(markdown) {
		candidates = append(candidates, visualEditorBlockCandidate{
			Start: heading.Start,
			Block: VisualEditorBlock{
				ID:       heading.ID,
				Kind:     "heading",
				Label:    heading.Label,
				Editable: true,
				Marker:   heading.Marker,
				Metadata: map[string]interface{}{
					"level": heading.Level,
				},
			},
		})
	}
	for idx, region := range parseVisualPaidBlockRegions(markdown) {
		label := fmt.Sprintf("会员区块 %d", idx+1)
		if region.Mode == "paid_once" {
			label = fmt.Sprintf("单篇付费区块 %d", idx+1)
		} else if region.Tier != "" {
			label = fmt.Sprintf("%s 可见区块 %d", region.Tier, idx+1)
		}
		candidates = append(candidates, visualEditorBlockCandidate{
			Start: region.Start,
			Block: VisualEditorBlock{
				ID:       region.ID,
				Kind:     "paid_block",
				Label:    label,
				Editable: true,
				Marker:   region.Marker,
				Metadata: map[string]interface{}{
					"mode":      region.Mode,
					"tier":      region.Tier,
					"has_inner": true,
					"inner":     region.Inner,
				},
			},
		})
	}
	for _, region := range parseVisualShortcodeRegions(markdown) {
		metadata := map[string]interface{}{"name": region.Name}
		for k, v := range region.Metadata {
			metadata[k] = v
		}
		if region.HasInner {
			metadata["has_inner"] = true
			metadata["inner"] = strings.Trim(region.Inner, "\n")
		}
		candidates = append(candidates, visualEditorBlockCandidate{
			Start: region.Start,
			Block: VisualEditorBlock{
				ID:       region.ID,
				Kind:     region.Name,
				Label:    region.Label,
				Editable: true,
				Marker:   region.Marker,
				Metadata: metadata,
			},
		})
	}
	for _, region := range parseVisualTableRegions(markdown) {
		candidates = append(candidates, visualEditorBlockCandidate{
			Start: region.Start,
			Block: VisualEditorBlock{
				ID:       region.ID,
				Kind:     "table",
				Label:    region.Label,
				Editable: true,
				Marker:   region.Marker,
				Metadata: map[string]interface{}{
					"has_inner": true,
					"inner":     region.Inner,
				},
			},
		})
	}
	for _, region := range parseVisualParagraphRegions(markdown) {
		candidates = append(candidates, visualEditorBlockCandidate{
			Start: region.Start,
			Block: VisualEditorBlock{
				ID:       region.ID,
				Kind:     "paragraph",
				Label:    region.Label,
				Editable: true,
				Marker:   region.Marker,
				Metadata: map[string]interface{}{
					"has_inner": true,
					"inner":     region.Inner,
				},
			},
		})
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Start == candidates[j].Start {
			return candidates[i].Block.ID < candidates[j].Block.ID
		}
		return candidates[i].Start < candidates[j].Start
	})
	blocks := make([]VisualEditorBlock, 0, len(candidates))
	for idx, candidate := range candidates {
		block := candidate.Block
		block.Order = idx + 1
		blocks = append(blocks, block)
	}
	return blocks
}

func stringPtrValue(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func BuildVisualEditorUpdateRequest(content *Content, componentID string, fields map[string]interface{}) (UpdateContentRequest, error) {
	req := UpdateContentRequest{}
	meta := map[string]interface{}{}
	if content != nil && content.MetaJSON != nil && strings.TrimSpace(*content.MetaJSON) != "" {
		_ = json.Unmarshal([]byte(*content.MetaJSON), &meta)
	}

	switch strings.TrimSpace(componentID) {
	case "hero":
		if v, ok := fields["cover_image_url"]; ok {
			value := strings.TrimSpace(interfaceStringVisual(v))
			req.CoverImageURL = &value
		}
		for _, key := range []string{"hero", "hero_image", "hero_layout"} {
			if v, ok := fields[key]; ok {
				if value := strings.TrimSpace(interfaceStringVisual(v)); value != "" {
					meta[key] = value
				} else {
					delete(meta, key)
				}
			}
		}
	case "toc":
		if v, ok := fields["show_toc"]; ok {
			meta["show_toc"] = interfaceBoolVisual(v)
		}
	case "access_gate":
		if v, ok := fields["visibility"]; ok {
			req.Visibility = strings.TrimSpace(interfaceStringVisual(v))
		}
		if v, ok := fields["access_policy"]; ok {
			if raw, err := json.Marshal(v); err == nil {
				req.AccessPolicy = raw
			}
		}
		if v, ok := fields["pricing_rule"]; ok {
			if raw, err := json.Marshal(v); err == nil {
				req.PricingRule = raw
			}
		}
	default:
		return req, fmt.Errorf("unsupported visual editor component: %s", componentID)
	}

	if len(meta) > 0 || componentID == "toc" || componentID == "hero" {
		if raw, err := json.Marshal(meta); err == nil {
			value := string(raw)
			req.MetaJSON = &value
		}
	}
	return req, nil
}

func ExtractVisualEditorMarkdown(componentID string, fields map[string]interface{}) (string, bool, error) {
	if strings.TrimSpace(componentID) != "article_blocks" {
		return "", false, fmt.Errorf("unsupported visual editor component: %s", componentID)
	}
	v, ok := fields["markdown"]
	if !ok {
		return "", false, fmt.Errorf("missing markdown field")
	}
	return interfaceStringVisual(v), true, nil
}

func ApplyVisualEditorBlockOperation(componentID, markdown string, fields map[string]interface{}) (string, bool, error) {
	if strings.TrimSpace(componentID) != "article_blocks" {
		return "", false, fmt.Errorf("unsupported visual editor component: %s", componentID)
	}
	raw, ok := fields["block_operation"]
	if !ok || raw == nil {
		return "", false, nil
	}
	payload, err := json.Marshal(raw)
	if err != nil {
		return "", false, fmt.Errorf("invalid block_operation")
	}
	var op VisualEditorBlockOperation
	if err := json.Unmarshal(payload, &op); err != nil {
		return "", false, fmt.Errorf("invalid block_operation")
	}
	blockID := strings.TrimSpace(op.BlockID)
	switch {
	case strings.HasPrefix(blockID, "paid-block-"):
		regions := parseVisualPaidBlockRegions(markdown)
		if len(regions) == 0 {
			return "", false, fmt.Errorf("no movable paid blocks found")
		}
		targetIdx := -1
		for idx, region := range regions {
			if region.ID == blockID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			return "", false, fmt.Errorf("unknown block id: %s", op.BlockID)
		}
		if strings.TrimSpace(op.Action) == "remove" {
			target := regions[targetIdx]
			next := markdown[:target.Start] + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) == "update" {
			replacement := applyVisualPaidBlockUpdate(regions[targetIdx], op.Fields)
			if strings.TrimSpace(replacement) == "" {
				return markdown, true, nil
			}
			target := regions[targetIdx]
			next := markdown[:target.Start] + replacement + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) != "move" {
			return "", false, fmt.Errorf("unsupported block_operation action: %s", op.Action)
		}
		swapIdx := targetIdx
		switch strings.TrimSpace(op.Direction) {
		case "up":
			swapIdx = targetIdx - 1
		case "down":
			swapIdx = targetIdx + 1
		default:
			return "", false, fmt.Errorf("unsupported move direction: %s", op.Direction)
		}
		if swapIdx < 0 || swapIdx >= len(regions) {
			return markdown, true, nil
		}
		a := regions[targetIdx]
		b := regions[swapIdx]
		if a.Start > b.Start {
			a, b = b, a
		}
		first := markdown[a.Start:a.End]
		second := markdown[b.Start:b.End]
		middle := markdown[a.End:b.Start]
		next := markdown[:a.Start] + second + middle + first + markdown[b.End:]
		return next, true, nil
	case strings.HasPrefix(blockID, "heading-"):
		regions := parseVisualHeadingRegions(markdown)
		if len(regions) == 0 {
			return "", false, fmt.Errorf("no movable heading blocks found")
		}
		targetIdx := -1
		for idx, region := range regions {
			if region.ID == blockID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			return "", false, fmt.Errorf("unknown block id: %s", op.BlockID)
		}
		if strings.TrimSpace(op.Action) == "update" {
			target := regions[targetIdx]
			replacement := applyVisualHeadingUpdate(target, op.Fields)
			if replacement == "" {
				return markdown, true, nil
			}
			next := markdown[:target.Start] + replacement + markdown[target.Start+len(target.Marker):]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) == "remove" {
			target := regions[targetIdx]
			next := markdown[:target.Start] + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) != "move" {
			return "", false, fmt.Errorf("unsupported block_operation action: %s", op.Action)
		}
		swapIdx := -1
		switch strings.TrimSpace(op.Direction) {
		case "up":
			for idx := targetIdx - 1; idx >= 0; idx-- {
				if regions[idx].Level == regions[targetIdx].Level {
					swapIdx = idx
					break
				}
			}
		case "down":
			for idx := targetIdx + 1; idx < len(regions); idx++ {
				if regions[idx].Level == regions[targetIdx].Level {
					swapIdx = idx
					break
				}
			}
		default:
			return "", false, fmt.Errorf("unsupported move direction: %s", op.Direction)
		}
		if swapIdx < 0 {
			return markdown, true, nil
		}
		a := regions[targetIdx]
		b := regions[swapIdx]
		if a.Start > b.Start {
			a, b = b, a
		}
		first := markdown[a.Start:a.End]
		second := markdown[b.Start:b.End]
		middle := markdown[a.End:b.Start]
		next := markdown[:a.Start] + second + middle + first + markdown[b.End:]
		return next, true, nil
	case strings.HasPrefix(blockID, "shortcode-"):
		regions := parseVisualShortcodeRegions(markdown)
		if len(regions) == 0 {
			return "", false, fmt.Errorf("no movable shortcode blocks found")
		}
		targetIdx := -1
		for idx, region := range regions {
			if region.ID == blockID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			return "", false, fmt.Errorf("unknown block id: %s", op.BlockID)
		}
		if strings.TrimSpace(op.Action) == "update" {
			target := regions[targetIdx]
			replacement := applyVisualShortcodeUpdate(target, op.Fields)
			if replacement == "" {
				return markdown, true, nil
			}
			next := markdown[:target.Start] + replacement + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) == "remove" {
			target := regions[targetIdx]
			next := markdown[:target.Start] + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) != "move" {
			return "", false, fmt.Errorf("unsupported block_operation action: %s", op.Action)
		}
		swapIdx := targetIdx
		switch strings.TrimSpace(op.Direction) {
		case "up":
			swapIdx = targetIdx - 1
		case "down":
			swapIdx = targetIdx + 1
		default:
			return "", false, fmt.Errorf("unsupported move direction: %s", op.Direction)
		}
		if swapIdx < 0 || swapIdx >= len(regions) {
			return markdown, true, nil
		}
		a := regions[targetIdx]
		b := regions[swapIdx]
		if a.Start > b.Start {
			a, b = b, a
		}
		first := markdown[a.Start:a.End]
		second := markdown[b.Start:b.End]
		middle := markdown[a.End:b.Start]
		next := markdown[:a.Start] + second + middle + first + markdown[b.End:]
		return next, true, nil
	case strings.HasPrefix(blockID, "table-"):
		regions := parseVisualTableRegions(markdown)
		if len(regions) == 0 {
			return "", false, fmt.Errorf("no movable table blocks found")
		}
		targetIdx := -1
		for idx, region := range regions {
			if region.ID == blockID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			return "", false, fmt.Errorf("unknown block id: %s", op.BlockID)
		}
		if strings.TrimSpace(op.Action) == "remove" {
			target := regions[targetIdx]
			next := markdown[:target.Start] + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) == "update" {
			replacement := applyVisualTableUpdate(regions[targetIdx], op.Fields)
			if strings.TrimSpace(replacement) == "" {
				return markdown, true, nil
			}
			target := regions[targetIdx]
			next := markdown[:target.Start] + replacement + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) != "move" {
			return "", false, fmt.Errorf("unsupported block_operation action: %s", op.Action)
		}
		swapIdx := targetIdx
		switch strings.TrimSpace(op.Direction) {
		case "up":
			swapIdx = targetIdx - 1
		case "down":
			swapIdx = targetIdx + 1
		default:
			return "", false, fmt.Errorf("unsupported move direction: %s", op.Direction)
		}
		if swapIdx < 0 || swapIdx >= len(regions) {
			return markdown, true, nil
		}
		a := regions[targetIdx]
		b := regions[swapIdx]
		if a.Start > b.Start {
			a, b = b, a
		}
		first := markdown[a.Start:a.End]
		second := markdown[b.Start:b.End]
		middle := markdown[a.End:b.Start]
		next := markdown[:a.Start] + second + middle + first + markdown[b.End:]
		return next, true, nil
	case strings.HasPrefix(blockID, "paragraph-"):
		regions := parseVisualParagraphRegions(markdown)
		if len(regions) == 0 {
			return "", false, fmt.Errorf("no movable paragraph blocks found")
		}
		targetIdx := -1
		for idx, region := range regions {
			if region.ID == blockID {
				targetIdx = idx
				break
			}
		}
		if targetIdx < 0 {
			return "", false, fmt.Errorf("unknown block id: %s", op.BlockID)
		}
		if strings.TrimSpace(op.Action) == "remove" {
			target := regions[targetIdx]
			next := markdown[:target.Start] + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) == "update" {
			replacement := applyVisualParagraphUpdate(regions[targetIdx], op.Fields)
			if strings.TrimSpace(replacement) == "" {
				return markdown, true, nil
			}
			target := regions[targetIdx]
			next := markdown[:target.Start] + replacement + markdown[target.End:]
			return next, true, nil
		}
		if strings.TrimSpace(op.Action) != "move" {
			return "", false, fmt.Errorf("unsupported block_operation action: %s", op.Action)
		}
		swapIdx := targetIdx
		switch strings.TrimSpace(op.Direction) {
		case "up":
			swapIdx = targetIdx - 1
		case "down":
			swapIdx = targetIdx + 1
		default:
			return "", false, fmt.Errorf("unsupported move direction: %s", op.Direction)
		}
		if swapIdx < 0 || swapIdx >= len(regions) {
			return markdown, true, nil
		}
		a := regions[targetIdx]
		b := regions[swapIdx]
		if a.Start > b.Start {
			a, b = b, a
		}
		first := markdown[a.Start:a.End]
		second := markdown[b.Start:b.End]
		middle := markdown[a.End:b.Start]
		next := markdown[:a.Start] + second + middle + first + markdown[b.End:]
		return next, true, nil
	default:
		return "", false, fmt.Errorf("unsupported block id: %s", op.BlockID)
	}
}

func interfaceStringVisual(v interface{}) string {
	switch value := v.(type) {
	case string:
		return value
	default:
		return ""
	}
}

func interfaceBoolVisual(v interface{}) bool {
	switch value := v.(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
}

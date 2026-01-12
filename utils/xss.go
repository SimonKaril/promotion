package utils

import (
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	promotion "git.168tzi.com/cash/promotion/types/promotion"
)

var (
	titlePolicy = bluemonday.StrictPolicy()
	linkPolicy  = bluemonday.StrictPolicy()
	descPolicy  = newDescPolicy()
)

// SanitizeLocalizedContent performs XSS-safe sanitization on the fields of
// a LocalizedContent message in-place using bluemonday policies.
func SanitizeLocalizedContent(c *promotion.LocalizedContent) {
	if c == nil {
		return
	}
	//c.Title = titlePolicy.Sanitize(c.Title)
	//c.ImageLink = linkPolicy.Sanitize(c.ImageLink)
	c.Description = restoreGreater(descPolicy.Sanitize(c.Description))
}

// SanitizeLocalizedContentsMap sanitizes every LocalizedContent value in the map.
func SanitizeLocalizedContentsMap(m map[string]*promotion.LocalizedContent) {
	if m == nil {
		return
	}
	for _, v := range m {
		SanitizeLocalizedContent(v)
	}
}

// SanitizeProto walks a proto message and sanitizes string fields that have
// custom field options `(sanitize_html)` or `(sanitize_text)` set in the
// .proto definition. It uses descriptorpb.FieldOptions' UninterpretedOption
// to detect these options without requiring generated extension bindings.
func SanitizeProto(m proto.Message) {
	if m == nil {
		return
	}
	sanitizeMessage(m.ProtoReflect())
}

func sanitizeMessage(m protoreflect.Message) {
	if !m.IsValid() {
		return
	}
	fields := m.Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		v := m.Get(fd)

		// Handle lists
		if fd.IsList() {
			if fd.Kind() == protoreflect.StringKind {
				lst := v.List()
				for j := 0; j < lst.Len(); j++ {
					s := lst.Get(j).String()
					s = sanitizeByFieldOptions(fd, s)
					lst.Set(j, protoreflect.ValueOfString(s))
				}
				continue
			}
			if fd.Kind() == protoreflect.MessageKind {
				lst := v.List()
				for j := 0; j < lst.Len(); j++ {
					// If the element is a LocalizedContent message, sanitize using the specialized helper.
					elemMsg := lst.Get(j).Message()
					if elemMsg.Descriptor().FullName() == protoreflect.FullName("promotion.LocalizedContent") {
						if pm := elemMsg.Interface(); pm != nil {
							if lc, ok := pm.(*promotion.LocalizedContent); ok {
								SanitizeLocalizedContent(lc)
								continue
							}
						}
					}
					sanitizeMessage(elemMsg)
				}
			}
			continue
		}

		// Handle maps
		if fd.IsMap() {
			mv := v.Map()
			mv.Range(func(mk protoreflect.MapKey, mvv protoreflect.Value) bool {
				if fd.MapValue().Kind() == protoreflect.StringKind {
					s := mvv.String()
					s = sanitizeByFieldOptions(fd, s)
					mv.Set(mk, protoreflect.ValueOfString(s))
				} else if fd.MapValue().Kind() == protoreflect.MessageKind {
					// If the map value is LocalizedContent, sanitize with the helper.
					mvMsg := mvv.Message()
					if mvMsg.Descriptor().FullName() == protoreflect.FullName("promotion.LocalizedContent") {
						if pm := mvMsg.Interface(); pm != nil {
							if lc, ok := pm.(*promotion.LocalizedContent); ok {
								SanitizeLocalizedContent(lc)
								return true
							}
						}
					}
					sanitizeMessage(mvMsg)
				}
				return true
			})
			continue
		}

		// Single fields
		switch fd.Kind() {
		case protoreflect.StringKind:
			if !v.IsValid() {
				continue
			}
			s := v.String()
			s = sanitizeByFieldOptions(fd, s)
			m.Set(fd, protoreflect.ValueOfString(s))
		case protoreflect.MessageKind:
			if v.IsValid() {
				// If this is a LocalizedContent message, use the specialized sanitizer.
				msg := v.Message()
				if msg.Descriptor().FullName() == protoreflect.FullName("promotion.LocalizedContent") {
					if pm := msg.Interface(); pm != nil {
						if lc, ok := pm.(*promotion.LocalizedContent); ok {
							SanitizeLocalizedContent(lc)
							break
						}
					}
				}
				sanitizeMessage(msg)
			}
		}
	}
}

func sanitizeByFieldOptions(fd protoreflect.FieldDescriptor, in string) string {
	if in == "" {
		return in
	}
	// fd.Options() underlying type should be *descriptorpb.FieldOptions
	if fd.Options() == nil {
		return in
	}
	// Try to convert to *descriptorpb.FieldOptions
	var fo *descriptorpb.FieldOptions
	if x, ok := fd.Options().(protoreflect.ProtoMessage); ok {
		if pm := x.ProtoReflect(); pm != nil {
			if v := pm.Interface(); v != nil {
				if cast, ok := v.(*descriptorpb.FieldOptions); ok {
					fo = cast
				}
			}
		}
	}
	if fo == nil {
		return in
	}

	// search uninterpreted options for our names
	if optionEnabled(fo, "sanitize_html") {
		return restoreGreater(descPolicy.Sanitize(in))
	}
	if optionEnabled(fo, "sanitize_text") {
		return restoreGreater(titlePolicy.Sanitize(in))
	}
	return in
}

// restoreGreater converts the HTML entity &gt; back to literal '>' while
// leaving other entities (like &lt;) escaped for safety.
func restoreGreater(s string) string {
	if s == "" {
		return s
	}
	return strings.ReplaceAll(s, "&gt;", ">")
}

func optionEnabled(fo *descriptorpb.FieldOptions, name string) bool {
	for _, u := range fo.GetUninterpretedOption() {
		// name is a sequence of NamePart; join them with '.' for easier matching
		parts := make([]string, 0, len(u.GetName()))
		for _, np := range u.GetName() {
			parts = append(parts, np.GetNamePart())
		}
		joined := strings.Join(parts, ".")
		// match plain or parenthesized extension name
		if strings.Contains(joined, name) || strings.Contains(joined, "("+name+")") {
			// if identifier_value explicitly set to false, treat as disabled
			if strings.EqualFold(u.GetIdentifierValue(), "false") {
				return false
			}
			// treat presence as enabled
			return true
		}
	}
	return false
}

func newDescPolicy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowLists()
	p.AllowTables()
	p.AllowStyling()
	p.AllowAttrs("style").OnElements("span", "p")
	p.AllowStyles("color").Matching(regexp.MustCompile("(?i)^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$")).Globally()
	p.AllowAttrs("class", "open", "data-tips", "xmlns", "width", "height", "viewBox", "fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "cx", "cy", "r", "d")
	return p
}

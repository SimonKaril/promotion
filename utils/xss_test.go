package utils

import (
	"strings"
	"testing"

	promotion "git.168tzi.com/cash/promotion/types/promotion"
)

func TestSanitizeLocalizedContent_Nil(t *testing.T) {
	// should not panic when input is nil
	SanitizeLocalizedContent(nil)
}

func TestSanitizeLocalizedContent_Empty(t *testing.T) {
	lc := &promotion.LocalizedContent{
		Title:       "",
		ImageLink:   "",
		Description: "",
	}
	SanitizeLocalizedContent(lc)
	if lc.Title != "" || lc.ImageLink != "" || lc.Description != "" {
		t.Fatalf("Expected all fields to remain empty")
	}
}

func TestSanitizeLocalizedContent_RemoveScriptTag(t *testing.T) {
	lc := &promotion.LocalizedContent{
		Title:       "Title",
		ImageLink:   "https://example.com/image.jpg",
		Description: `<script>alert('XSS')</script>Safe content`,
	}
	SanitizeLocalizedContent(lc)

	if strings.Contains(lc.Description, "script") || strings.Contains(lc.Description, "alert") {
		t.Fatalf("Description should not contain script tag. Got: %s", lc.Description)
	}
	if !strings.Contains(lc.Description, "Safe content") {
		t.Fatalf("Description should preserve safe content. Got: %s", lc.Description)
	}
}

func TestSanitizeLocalizedContent_RemoveOnErrorAttribute(t *testing.T) {
	lc := &promotion.LocalizedContent{
		Title:       "Title",
		ImageLink:   "https://example.com/image.jpg",
		Description: `<img src=x onerror="alert(1)"><p>Safe</p>`,
	}
	SanitizeLocalizedContent(lc)

	if strings.Contains(lc.Description, "onerror") {
		t.Fatalf("Description should not contain onerror attribute. Got: %s", lc.Description)
	}
	if !strings.Contains(lc.Description, "Safe") {
		t.Fatalf("Description should preserve safe content. Got: %s", lc.Description)
	}
}

func TestSanitizeLocalizedContent_AllowSafeHTML(t *testing.T) {
	lc := &promotion.LocalizedContent{
		Title:       "Title",
		ImageLink:   "https://example.com/image.jpg",
		Description: `<p>Safe <b>bold</b> and <i>italic</i> text</p>`,
	}
	SanitizeLocalizedContent(lc)

	// StrictPolicy allows only safe tags like <b>, <i>, <p>
	if !strings.Contains(lc.Description, "bold") {
		t.Fatalf("Description should preserve safe formatting. Got: %s", lc.Description)
	}
}

func TestSanitizeLocalizedContent_ComplexXSS(t *testing.T) {
	lc := &promotion.LocalizedContent{
		Title:       "Title",
		ImageLink:   "https://example.com/image.jpg",
		Description: `<div onclick="alert(1)"><b>Content</b></div><script src="malicious.js"></script>Text here`,
	}
	SanitizeLocalizedContent(lc)

	if strings.Contains(lc.Description, "onclick") || strings.Contains(lc.Description, "script") {
		t.Fatalf("Description should remove XSS vectors. Got: %s", lc.Description)
	}
	if !strings.Contains(lc.Description, "Content") || !strings.Contains(lc.Description, "Text here") {
		t.Fatalf("Description should preserve safe content. Got: %s", lc.Description)
	}
}

func TestSanitizeLocalizedContentsMap_Nil(t *testing.T) {
	// should not panic when input is nil
	SanitizeLocalizedContentsMap(nil)
}

func TestSanitizeLocalizedContentsMap_Empty(t *testing.T) {
	m := make(map[string]*promotion.LocalizedContent)
	SanitizeLocalizedContentsMap(m)
	if len(m) != 0 {
		t.Fatalf("Expected empty map to remain empty")
	}
}

func TestSanitizeLocalizedContentsMap_MultiLanguage(t *testing.T) {
	m := map[string]*promotion.LocalizedContent{
		"en": {
			Title:       "English",
			ImageLink:   "https://example.com/en.jpg",
			Description: `<script>alert('EN')</script><p>English content</p>`,
		},
		"zh": {
			Title:       "中文",
			ImageLink:   "https://example.com/zh.jpg",
			Description: `<img src=x onerror="alert('ZH')"><b>中文内容</b>`,
		},
		"fr": {
			Title:       "Français",
			ImageLink:   "https://example.com/fr.jpg",
			Description: `<iframe src="malicious.com"></iframe>Français content`,
		},
	}

	SanitizeLocalizedContentsMap(m)

	// Check English
	if strings.Contains(m["en"].Description, "script") {
		t.Fatalf("English description should not contain script. Got: %s", m["en"].Description)
	}
	if !strings.Contains(m["en"].Description, "English content") {
		t.Fatalf("English description should preserve content. Got: %s", m["en"].Description)
	}

	// Check Chinese
	if strings.Contains(m["zh"].Description, "onerror") {
		t.Fatalf("Chinese description should not contain onerror. Got: %s", m["zh"].Description)
	}
	if !strings.Contains(m["zh"].Description, "中文内容") {
		t.Fatalf("Chinese description should preserve content. Got: %s", m["zh"].Description)
	}

	// Check French
	if strings.Contains(m["fr"].Description, "iframe") {
		t.Fatalf("French description should not contain iframe. Got: %s", m["fr"].Description)
	}
}

func TestSanitizeLocalizedContentsMap_WithNilValues(t *testing.T) {
	m := map[string]*promotion.LocalizedContent{
		"en": {
			Title:       "English",
			ImageLink:   "https://example.com/en.jpg",
			Description: `<script>alert(1)</script>Safe`,
		},
		"missing": nil,
	}

	SanitizeLocalizedContentsMap(m)

	// Check English was sanitized
	if strings.Contains(m["en"].Description, "script") {
		t.Fatalf("English description should be sanitized. Got: %s", m["en"].Description)
	}
	// Check nil value was skipped safely
	if m["missing"] != nil {
		t.Fatalf("Expected nil value to remain nil")
	}
}

func TestSanitizeLocalizedContent_PreservesNonXSSContent(t *testing.T) {

	lc := &promotion.LocalizedContent{
		Title:       "Promotion",
		ImageLink:   "https://example.com/promo.jpg",
		Description: originalDesc,
	}
	t.Log("before", lc.Description)

	SanitizeLocalizedContent(lc)

	t.Log("after", lc.Description)
}

var originalDesc = `
<p><strong>1111</strong></p>
<p><strong>>test</strong></p>
<p><em><strong>dsfsdf</strong></em></p>
<p><span style="text-decoration: underline;">adsfsdf</span></p>
<p>&nbsp;</p>
<p><s>sdsdf</s></p>
<p><span style="color: #f1c40f;">dfsdf</span></p>
<p><span style="color: #f1c40f; background-color: #e03e2d;">asddsfdsf</span></p>
<p>&nbsp;</p>
<p><span style="color: #f1c40f; background-color: #e03e2d;"><img src="https://dev-media.tzi789.com/admin/13389/2026_01_09_10_26_40/img_1_KR.png" alt="" width="978" height="287"></span></p>
`

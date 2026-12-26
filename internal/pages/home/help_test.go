package home

import (
	"strings"
	"testing"

	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/internal/testutil"
)

func TestGenerateHelpTemplate_RemovesSettingsAndFeedbackEntries(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{EnableGuide: true, EnableEditor: true})

	html := string(GenerateHelpTemplate("zh"))
	blocked := []string{
		`title="Theme"`,
		`title="Search"`,
		`title="Appearance"`,
		`title="Application"`,
		`title="Feedback"`,
		define.SettingPages.Theme.Path,
		define.SettingPages.Search.Path,
		define.SettingPages.Appearance.Path,
		define.SettingPages.Others.Path,
		"https://github.com/junfuchang/superflare/issues",
	}
	for _, token := range blocked {
		if strings.Contains(html, token) {
			t.Fatalf("help template should not contain %q in %s", token, html)
		}
	}
}

func TestGenerateHelpTemplate_DefaultsToChinese(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{})
	html := string(GenerateHelpTemplate(""))
	expected := []string{`title="首页"`, `title="帮助"`, `title="应用设置"`, `title="图标库"`}
	for _, token := range expected {
		if !strings.Contains(html, token) {
			t.Fatalf("help template should contain %q in %s", token, html)
		}
	}
}

func TestGenerateHelpTemplate_AlignsIconText(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{})

	html := string(GenerateHelpTemplate("zh"))
	if !strings.Contains(html, `class="app-text has-icon"`) {
		t.Fatalf("expected help cards to reserve icon space, got %s", html)
	}
	if strings.Contains(html, `<div class="app-text">`) {
		t.Fatalf("expected help cards to avoid unaligned text containers, got %s", html)
	}
}

func TestGenerateHelpTemplate_UsesReadableChineseLabels(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{EnableGuide: true, EnableEditor: true})

	html := string(GenerateHelpTemplate("zh"))
	for _, token := range []string{`title="使用向导"`, `title="在线编辑"`, `title="图标库"`} {
		if !strings.Contains(html, token) {
			t.Fatalf("help template should contain readable Chinese label %q in %s", token, html)
		}
	}
	for _, token := range []string{"浣跨敤", "鍦ㄧ嚎", "鍥炬爣"} {
		if strings.Contains(html, token) {
			t.Fatalf("help template should not contain mojibake token %q in %s", token, html)
		}
	}
}

func TestGenerateHelpTemplate_UsesEnglishWhenLocaleIsEnglish(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{})
	html := string(GenerateHelpTemplate("en-US"))
	expected := []string{`title="Home"`, `title="Help"`, `title="Settings"`, `title="Icons"`}
	for _, token := range expected {
		if !strings.Contains(html, token) {
			t.Fatalf("help template should contain %q in %s", token, html)
		}
	}
}

func TestGenerateHelpTemplateFallsBackWhenIconLookupFails(t *testing.T) {
	orig := getHelpIconByName
	getHelpIconByName = func(string) string { return "" }
	defer func() { getHelpIconByName = orig }()
	testutil.UseRuntimeFlags(t, model.Flags{})

	html := string(GenerateHelpTemplate("zh"))
	if !strings.Contains(html, "<svg") {
		t.Fatalf("expected builtin fallback svg icon, got %s", html)
	}
}

func TestGenerateHelpTemplateKeepsRuntimeFeatureFlagsAfterAppFlagsChange(t *testing.T) {
	testutil.UseRuntimeFlags(t, model.Flags{EnableGuide: true, EnableEditor: true})

	define.AppFlags = model.Flags{EnableGuide: false, EnableEditor: false}

	html := string(GenerateHelpTemplate("en"))
	for _, token := range []string{`title="Guide"`, `title="Editor"`} {
		if !strings.Contains(html, token) {
			t.Fatalf("expected help template to preserve runtime feature %q in %s", token, html)
		}
	}
}

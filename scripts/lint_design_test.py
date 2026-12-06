#!/usr/bin/env python3
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import lint_design


class SelectedRuleTest(unittest.TestCase):
    def check(self, rel: str, code: str) -> list[str]:
        return lint_design.check_text(rel, code, set(), set())

    def test_rejects_raw_selected_calls(self) -> None:
        cases = [
            ("internal/ai/deep_ui.go", "btn.Selected(active)"),
            ("internal/app/sidebar.go", "FocusRing(false).Role(ui.RoleTreeItem).Selected(highlighted).Label(name)"),
            ("internal/app/sidebar_icon_picker.go", "Cursor(ui.CursorPointer).FocusRing(false).\n\t\tSelected(selected).Label(name)"),
            ("internal/app/titlebar_tabs.go", "Role(ui.RoleTab).Selected(true).Label(title)"),
            ("internal/export/view.go", "Role(ui.RoleRadio).Selected(selected).Label(id)"),
            ("internal/ui/dot_pager.go", "Role(ui.RoleTab).Selected(isActive)"),
        ]
        for rel, snippet in cases:
            with self.subTest(rel=rel):
                problems = self.check(rel, f"package p\nfunc f() {{\n\t{snippet}\n}}\n")
                self.assertEqual(len(problems), 1, problems)
                self.assertIn(".AccessSelected(", problems[0])

    def test_allows_access_selected_fields_and_other_methods(self) -> None:
        code = """package p
func Selected(ok bool) bool { return ok }
func f() {
	btn.AccessSelected(active)
	btn.FocusRing(false).
		AccessSelected(active).Label(name)
	bg := pal.Selected
	kind := cfg.Selected
	if info.Selected {
		_ = s.isTableWholeSelected(id)
	}
}
"""
        self.assertEqual(self.check("internal/app/sidebar.go", code), [])

    def test_ignores_comments_and_respects_opt_out(self) -> None:
        code = """package p
func f() {
	// Avoid .Selected(true) on custom surfaces.
	btn.AccessSelected(active) // not .Selected(active)
	btn.Selected(true) // design:allow
	url := "https://example.com/path"
	_ = url
}
"""
        self.assertEqual(self.check("internal/app/sidebar.go", code), [])

    def test_strip_line_comment_preserves_string_urls(self) -> None:
        line = 'u := "https://example.com" // trailing .Selected(true)'
        self.assertEqual(
            lint_design._strip_line_comment(line),
            'u := "https://example.com" ',
        )


if __name__ == "__main__":
    unittest.main()

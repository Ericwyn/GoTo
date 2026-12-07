package desktop

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// selectorCalls returns the "pkg.Name" calls of the non-test Go files in dir,
// as "file:line" strings. It parses the source, so comments and strings that
// mention an API are not counted.
func selectorCalls(t *testing.T, dir string, pkg, name string) []string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			// Unwrap a generic instantiation such as ui.SelectBase[string](…).
			fun := call.Fun
			switch f := fun.(type) {
			case *ast.IndexExpr:
				fun = f.X
			case *ast.IndexListExpr:
				fun = f.X
			}
			sel, ok := fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != name {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != pkg {
				return true
			}
			pos := fset.Position(call.Pos())
			found = append(found, fmt.Sprintf("%s:%d", pos.Filename, pos.Line))
			return true
		})
	}
	return found
}

// methodCalls returns method calls in non-test Go files in dir.
func methodCalls(t *testing.T, dir, name string) []string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				pos := fset.Position(call.Pos())
				found = append(found, fmt.Sprintf("%s:%d", pos.Filename, pos.Line))
			}
			return true
		})
	}
	return found
}

// TestNoNativeMenuButtonsRemain is the static half of the U19 contract: every
// in-app drop-down must draw its menu inside the window. A ui.MenuButton asks
// the operating system for the menu surface and is therefore forbidden in the
// desktop package; uikit.MenuButton (the PopoverMenuButton baseline) or
// uikit.Select is the only entry point.
//
// Right-click context menus (ui.PopoverMenu) and the macOS top-level menu bar
// are not drop-down selectors and are not covered by this scan.
func TestNoNativeMenuButtonsRemain(t *testing.T) {
	if got := selectorCalls(t, ".", "ui", "MenuButton"); len(got) > 0 {
		t.Fatalf("native ui.MenuButton remains in the desktop package:\n%s", strings.Join(got, "\n"))
	}
	if got := selectorCalls(t, "uikit", "ui", "MenuButton"); len(got) > 0 {
		t.Fatalf("native ui.MenuButton remains in the uikit package:\n%s", strings.Join(got, "\n"))
	}
	if got := selectorCalls(t, ".", "ui", "Select"); len(got) > 0 {
		t.Fatalf("ui.Select bypasses the themed uikit.Select:\n%s", strings.Join(got, "\n"))
	}
	if got := selectorCalls(t, "uikit", "ui", "Select"); len(got) > 0 {
		t.Fatalf("ui.Select bypasses the themed uikit.Select:\n%s", strings.Join(got, "\n"))
	}
}

// TestWindowsKeepMenusDrawn locks the MyGo v0.11 presentation policy: the
// application windows draw popup menus with the app theme rather than falling
// back to platform menus for MyGo's built-in widgets.
func TestWindowsKeepMenusDrawn(t *testing.T) {
	m, _ := newTestManager(t)
	if err := m.openProject(writeProject(t, "Drawn Menus")); err != nil {
		t.Fatal(err)
	}
	a := m.workspaces[0]
	var projectMenu, welcomeMenu ui.MenuPresentation = ui.SystemMenus, ui.SystemMenus
	project := ui.NewTester(func(c *ui.Context) {
		a.View(c)
		projectMenu = c.MenuPresentation()
	}, 1000, 760)
	project.Frame()
	m.showWelcome("")
	welcome := ui.NewTester(func(c *ui.Context) {
		m.welcome.view(c)
		welcomeMenu = c.MenuPresentation()
	}, 560, 420)
	welcome.Frame()
	if projectMenu != ui.PopoverMenus || welcomeMenu != ui.PopoverMenus {
		t.Fatalf("menu presentation project=%v welcome=%v, want PopoverMenus", projectMenu, welcomeMenu)
	}
}

// TestSelectUsesBuiltInMenu checks the themed select no longer reimplements a
// popup on SelectBase: MyGo's menu owns keyboard, focus, placement and rows.
func TestSelectUsesBuiltInMenu(t *testing.T) {
	for _, dir := range []string{".", "uikit"} {
		if got := selectorCalls(t, dir, "ui", "SelectBase"); len(got) > 0 {
			t.Fatalf("ui.SelectBase remains in %s:\n%s", dir, strings.Join(got, "\n"))
		}
	}
}

// TestMenuPrimitivesStayCentralized keeps the palette, panel and row styles in
// the shared uikit helpers. Direct calls are allowed only in uikit/menu.go.
func TestMenuPrimitivesStayCentralized(t *testing.T) {
	for _, name := range []string{"PopoverMenu", "PopoverMenuButton"} {
		if got := methodCalls(t, ".", name); len(got) > 0 {
			t.Fatalf("direct .%s remains outside uikit:\n%s", name, strings.Join(got, "\n"))
		}
		got := methodCalls(t, "uikit", name)
		for _, call := range got {
			if filepath.Base(strings.Split(call, ":")[0]) != "menu.go" {
				t.Fatalf("direct .%s must stay in uikit/menu.go, got %s", name, call)
			}
		}
	}
}

// TestOpenTabsMenuIsDrawnInWindow proves one migrated call site end to end:
// the tab overflow menu now opens the in-window themed menu, keeps its
// submenus and bulk actions, and still closes the tabs.
func TestOpenTabsMenuIsDrawnInWindow(t *testing.T) {
	a, ps := openTestProject(t, "MenuUnificationTabs")
	openRequestTabs(t, ps, "Alpha", "Beta", "Gamma")
	tt := ui.NewTester(a.View, 1100, 820)
	tt.Frame()

	label := fmt.Sprintf(a.msg().OpenTabsMenu, 3)
	if err := tt.Click(label); err != nil {
		t.Fatalf("click open-tabs menu: %v", err)
	}
	tt.Frame()
	if !tt.HasText(a.msg().CloseAll) {
		t.Fatalf("drawn open-tabs menu missing Close All; texts=%v", tt.Texts())
	}
	if err := tt.Click(a.msg().CloseAll); err != nil {
		t.Fatalf("choose Close All: %v", err)
	}
	tt.Frame()
	if len(ps.tabs) != 0 {
		t.Fatalf("Close All left %d tabs open", len(ps.tabs))
	}
}

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const importsYAML = "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\nexceptions:\n  []\n"

func TestPHPImportsFollowTheTable(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": importsYAML,
		"arch.md": "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n" +
			"| app/Http | app/Services, app/Models | |\n| app/Services | app/Models | |\n| app/Models | app/Concerns | Illuminate\\Support\\Facades\\DB |\n",
		"composer.json": `{"autoload": {"psr-4": {"App\\": "app/", "Database\\Factories\\": "database/factories/"}}}`,
		// Allowed, grouped, aliased, and a trait use inside the class body.
		"app/Http/Controllers/GiftController.php": "<?php\nnamespace App\\Http\\Controllers;\n\nuse App\\Models\\{GiftCard, Gift as G};\nuse App\\Services\\GiftCardService;\nuse Illuminate\\Http\\Request;\n\nclass GiftController\n{\n    use App\\Http\\Concerns\\Paginates;\n}\n",
		// A model reaching up into a service, and a facade it must not use.
		"app/Models/GiftCard.php": "<?php\nnamespace App\\Models;\n\n/* use App\\Http\\Nothing; */\nuse App\\Concerns\\Auditable;\nuse App\\Services\\GiftCardService; // the break\nuse Illuminate\\Support\\Facades\\DB;\n\nfinal class GiftCard\n{\n    use Auditable;\n}\n",
		// A service reaching into a controller, across two lines.
		"app/Services/GiftCardService.php": "<?php\nnamespace App\\Services;\n\nuse App\\Models\\GiftCard,\n    App\\Http\\Controllers\\GiftController;\n\nclass GiftCardService {}\n",
		"tests/Feature/GiftTest.php":       "<?php\nuse App\\Http\\Controllers\\GiftController;\n",
	})
	out, _, err := run(t, dir, "audit")
	if err == nil {
		t.Fatalf("exited 0:\n%s", out)
	}
	for _, want := range []string{
		"app/Models/GiftCard.php imports app/Services/GiftCardService. app/Models may use: app/Concerns.",
		"app/Models/GiftCard.php imports Illuminate/Support/Facades/DB. app/Models must not use",
		"app/Services/GiftCardService.php imports app/Http/Controllers/GiftController.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, not := range []string{"GiftController.php imports", "Nothing", "GiftTest.php", "Paginates"} {
		if strings.Contains(out, not) {
			t.Fatalf("unexpected %q in:\n%s", not, out)
		}
	}
}

func TestPHPUseNames(t *testing.T) {
	cases := map[string]string{
		`use App\Models\User;`:                          "App\\Models\\User",
		`use \App\Models\User as U;`:                    "App\\Models\\User",
		`use function App\Support\helper;`:              "App\\Support\\helper",
		`use App\Models\{User, Slot as S, function f};`: "App\\Models\\User,App\\Models\\Slot,App\\Models\\f",
	}
	for stmt, want := range cases {
		if got := strings.Join(phpUseNames(stmt), ","); got != want {
			t.Errorf("%s: got %s, want %s", stmt, got, want)
		}
	}
}

func TestTypeScriptImportsFollowTheTable(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": importsYAML,
		"arch.md": "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n" +
			"| src/app/pages | src/app/core, src/app/shared | |\n| src/app/core | nothing in this module | @ionic/angular |\n| src/app/shared | src/app/core | |\n",
		"tsconfig.json":                 "/* comment */\n{\n  \"compilerOptions\": {\n    \"baseUrl\": \"./\",\n    \"paths\": { \"@core/*\": [\"src/app/core/*\"] },\n  }\n}\n",
		"src/app/core/api.service.ts":   "export class Api {}\n",
		"src/app/shared/button.ts":      "export const b = 1;\n",
		"src/app/pages/admin/report.ts": "export const r = 1;\n",
		// Allowed: relative, alias, baseUrl, and packages outside the table.
		"src/app/pages/home/home.page.ts": "import { Component } from '@angular/core';\nimport {\n  Api,\n} from '../../core/api.service';\nimport type { X } from '@core/api.service';\nimport { b } from 'src/app/shared/button';\nconst url = 'https://x.test/a'; // not an import\nimport { r } from '../admin/report';\n",
		// Breaks: core reaching into pages, a lazy route, and a denied package.
		"src/app/core/router.ts":           "import { IonApp } from '@ionic/angular';\n// import { Old } from '../pages/old';\nexport const routes = [{ loadComponent: () => import('../pages/home/home.page') }];\nexport * from '../shared/button';\n",
		"src/app/core/api.service.spec.ts": "import '../pages/home/home.page';\n",
	})
	out, _, err := run(t, dir, "audit")
	if err == nil {
		t.Fatalf("exited 0:\n%s", out)
	}
	for _, want := range []string{
		"src/app/core/router.ts imports @ionic/angular. src/app/core must not use @ionic/angular.",
		"src/app/core/router.ts imports src/app/pages/home/home.page. src/app/core may use: nothing in this module.",
		"src/app/core/router.ts imports src/app/shared/button.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, not := range []string{"home.page.ts imports", "pages/old", "spec.ts"} {
		if strings.Contains(out, not) {
			t.Fatalf("unexpected %q in:\n%s", not, out)
		}
	}
}

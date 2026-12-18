# `qakit` — Architektura i Plan Rozwoju (Roadmap)

> **Fundament:** Oddzielenie wiedzy QA, standardów i deterministycznych bramek jakości od zmieniających się modeli LLM oraz narzędzi (IDE/CLI) — w jednej binarce Go (`cobra` + `//go:embed`).

```mermaid
flowchart LR
    V01["v0.1.0 ✅<br/>Core + ai-overlay<br/>5 adapterów + CI/Release"]
    V01X["v0.1.x ✅<br/>Dogfooding + status<br/>+ TUI (huh)"]
    V02["v0.2.0 ✅<br/>Presety domenowe<br/>+ qakit add"]
    V03["v0.3.0 ✅<br/>qakit mcp (stdio)<br/>Tools / Resources / Prompts"]
    V04["v0.4.0–0.4.3 ✅<br/>go-api + Copilot<br/>hardening MCP/init/doctor"]
    V044["v0.4.4 ✅<br/>batch JSON-RPC, wersje w doctorze,<br/>podpisy + arm64, dedup refactor"]
    V045["v0.4.5 ✅<br/>moduł hooks, qakit verify,<br/>sondy BOLA/BFLA/MA"]
    V048["v0.4.6–0.4.12 ✅<br/>uczciwe bramki, poprawki MCP,<br/>Job Object, szczelny hook k6"]
    V05["v0.5.0 ✅<br/>6 skilli, Biome, WCAG 2.2,<br/>verify.gates, --overlay, git-hooks"]
    V06["v0.6.0–0.7.0 ✅<br/>vitest, pact, llm-evals,<br/>MCP 2026-07-28, lockfile"]
    V08["v0.8.0–0.9.1 ✅<br/>Homebrew/Scoop/Winget,<br/>test-plans, config/, symlink hardening"]
    V010["v0.10.0 ✅<br/>python-pytest, bug-triage,<br/>overlay status, engine subpackages"]
    V100["v1.0.0 ✅<br/>Kontrakty, OVERLAYS.md,<br/>security-reg (py/llm), hardening"]
    V110["v1.1.0 ✅<br/>qakit audit, Copilot hooks,<br/>skill meta-evals"]
    V120["v1.2.0 ✅<br/>audit baseline + SARIF, flaky gates,<br/>podpisane overlaye, hardening"]
    V130["v1.3.0 ✅<br/>qakit check, ratchet, explain, report,<br/>quarantine, uninstall, nowe moduły"]
    V140["v1.4.0–1.4.1 ✅<br/>monorepo (--recursive),<br/>hooki fail-closed, .env w presetach"]
    V150["v1.5.0 ✅<br/>Cursor + OpenCode, init --install,<br/>presety TS (menu/clean, tsx)"]
    V160["v1.6.0–1.6.1 ✅<br/>zed/windsurf/cline/aider, quarantine,<br/>diff/report --recursive, qakit_report,<br/>extends (schema v2), shard/changed"]
    V170["v1.7.0 ✅<br/>7 reguł audit + --explain + disable,<br/>test-count ratchet, qakit trace,<br/>JUnit/duration/pyramid, doctor --env,<br/>3 moduły + recursive SARIF/JUnit"]
    V180["v1.8.0–1.8.1 ✅<br/>mobile-e2e, qakit gen/watch/mutation,<br/>verify --tags, audit --prune-expired,<br/>Playwright 1.66, bun, retries audit"]
    V190["v1.9.0 ✅<br/>qakit radar + OSV + MCP, report --html,<br/>explain guides, bug-bash, references/*.md,<br/>Win11 icon, plugin manifests"]
    V1100["v1.10.0 ✅<br/>site-crawl, web-scraping,<br/>mobile-e2e audit + adb + JUnit"]
    V1110["v1.11.0 ✅<br/>init zakłada repo Git,<br/>web-e2e = ESM"]
    V1120["v1.12.0–1.12.1 ✅<br/>qa-pipeline core orchestrator,<br/>init/web-scraping fixes"]
    V1130["v1.13.0 ✅<br/>java-junit, dotnet/python-playwright,<br/>block audit, --pr-comment, trace --since"]
    V1140["v1.14.0 ✅<br/>java-playwright, Java/C# audit,<br/>multi-CI, SBOM + attestations"]

    V01 --> V01X --> V02 --> V03 --> V04 --> V044 --> V045 --> V048 --> V05 --> V06 --> V08 --> V010 --> V100 --> V110 --> V120 --> V130 --> V140 --> V150 --> V160 --> V170 --> V180 --> V190 --> V1100 --> V1110 --> V1120 --> V1130 --> V1140
```

---

## 1. Architektura procesu (niezmienne filary)

### 1.1. Cztery niezależne warstwy (wersjonowane w Git)
| Warstwa | Rola | Zasada projektowa |
| :--- | :--- | :--- |
| **Skills (`SKILL.md`)** | Wiedza domenowa i twarde ograniczenia | Zestaw decyzji i zakazów — nigdy podręcznik składni (oszczędność kontekstu i tokenów). |
| **Agents (Role)** | Etapy potoku wykonawczego | Jasny podział odpowiedzialności i kryteria zakończenia fazy. |
| **MCP** | Deterministyczny dostęp do narzędzi / API / przeglądarki | Ten sam silnik co CLI, zero osobnej logiki biznesowej. |
| **Adapters / Hooks** | Cienki klej pod konkretnego klienta AI | Wspólny mianownik bez gonienia każdego niestandardowego ficzeru IDE. |

### 1.2. Potok wykonawczy i Fast-Track
* **Pełny potok (*Make it work → Make it right*):**  
  `qa-planner` (specyfikacja z OpenAPI/UI, bez kodu) → `qa-writer` (prosty, działający test w jednym pliku) → `qa-refactor` (docelowa architektura, zero zmiany zachowania) → `qa-review` (surowy audyt w świeżym kontekście / innym modelu).
* **Ścieżka Fast-Track (małe zmiany):**  
  `qa-writer` → `qa-quality-gates` dla pojedynczych poprawek selektora, drobnego edge-case'u lub aktualizacji danych testowych.

### 1.3. Deterministyczne bramki jakości (Quality Gates)
* **Lintery i static checks:** wymuszane narzędziami (`go vet`, `golangci-lint`, Biome/ESLint, typecheck), nigdy samą prośbą w prompcie.
* **Green twice in a row:** każdy nowy lub zmodyfikowany test musi przejść **2× z rzędu** bez edycji pomiędzy uruchomieniami (`-count=2`, `--repeat-each=2`).
* **Limit 3 prób naprawy:** po 3 nieudanych próbach agent zatrzymuje się, raportuje diagnostykę i prosi o decyzję.
* **Approval Gate w review:** najpierw raport znalezisk (`Blocker` / `Major` / `Minor`), edycja plików dopiero po jawnej akceptacji.
* **Core + Project Overlay:** lokalny `AGENTS.md` (`managed: false`) zawsze nadpisuje reguły globalne i przechowuje słownik domeny, autoryzację, komendy weryfikacyjne oraz rejestr wyjątków legacy.
* **Higiena testów i bezpieczeństwo:** cleanup przez hooki frameworka (`afterEach`, `t.Cleanup`, fixtures) zamiast ręcznego `try/finally`; zakaz logowania surowych tokenów, ciasteczek i sekretów.

---

## 2. Mapa adapterów klientów AI

`qakit` wykorzystuje wspólny standard (`AGENTS.md` + `.agents/skills/<name>/SKILL.md`), dzięki czemu pliki są deduplikowane i nie rozjeżdżają się między narzędziami:

| Adapter | Status | Kontekst projektu (always-on) | Skille (`SKILL.md`) | Role / Agenci |
| :--- | :--- | :--- | :--- | :--- |
| **`agy`** (Google Antigravity) | ✅ v0.1 | `AGENTS.md` | `.agents/skills/<name>/SKILL.md` | jako skille (`.agents/skills/<rola>/SKILL.md`, `user-invocable`) |
| **`claude`** (Claude Code) | ✅ v0.1 | `CLAUDE.md` (`@AGENTS.md`) | `.claude/skills/<name>/SKILL.md` | `.claude/agents/<name>.md` |
| **`codex`** (OpenAI Codex CLI) | ✅ v0.1 | `AGENTS.md` | `.agents/skills/<name>/SKILL.md` | jako skille (`.agents/skills/<rola>/SKILL.md`, `user-invocable`) |
| **`gemini`** (Gemini CLI) | ✅ v0.1 | `GEMINI.md` (`@./AGENTS.md`) | `.agents/skills/<name>/SKILL.md` | jako skille (`.agents/skills/<rola>/SKILL.md`, `user-invocable`) |
| **`vibe`** (Mistral Vibe CLI) | ✅ v0.1 | `AGENTS.md` | `.agents/skills/<name>/SKILL.md` | `.vibe/agents/<name>.toml` + `.vibe/prompts/<name>.md` |
| **`copilot`** (GitHub Copilot) | ✅ v0.4 | `.github/copilot-instructions.md` | `.agents/skills/<name>/SKILL.md` | `.github/agents/*.agent.md` |
| **`cursor`** (Cursor) | ✅ v1.5.0 | `AGENTS.md` | `.agents/skills/<name>/SKILL.md` | `.cursor/agents/<name>.md` (`readonly: true` dla ról tylko do odczytu) |
| **`opencode`** (OpenCode) | ✅ v1.5.0 | `AGENTS.md` | `.opencode/skills/<name>/SKILL.md` | `.opencode/agents/<name>.md` (`mode: subagent` + blok `permission`) |
| **`zed`** (Zed) | ✅ v1.6.0 | `AGENTS.md` (pierwszy trafiony plik z listy Zed, dlatego bez `.rules`) | `.agents/skills/<name>/SKILL.md` | jako skille (`.agents/skills/<rola>/SKILL.md`, `user-invocable`) |
| **`windsurf`** (Windsurf/Cascade) | ✅ v1.6.0 | `AGENTS.md` (root, always-on) | `.agents/skills/<name>/SKILL.md` | jako skille w `.agents/skills/`; bez duplikatu w `.windsurf/rules/` |
| **`cline`** (Cline) | ✅ v1.6.0 | `AGENTS.md` | `.agents/skills/<name>/SKILL.md` | jako skille w `.agents/skills/`; istniejący `.clinerules/` nietknięty |
| **`aider`** (Aider) | ✅ v1.6.0 | `CONVENTIONS.md` + `.aider.conf.yml` (`read:` → `AGENTS.md`) | `.agents/skills/<name>/SKILL.md` | brak natywnego mechanizmu ról — wiedza w `AGENTS.md` |

---

## 3. Kontrakt manifestu `.qakit.json` i bezpieczniki

```json
{
  "schemaVersion": 2,
  "qakitVersion": "1.14.2",
  "preset": "ai-overlay",
  "modules": ["bug-triage"],
  "overlay": "https://github.com/acme/qa-overlay.git#main",
  "adapters": ["agy", "claude", "codex", "copilot", "cursor", "gemini", "opencode", "vibe"],
  "verify": {
    "gates": [
      { "name": "vet", "command": ["go", "vet", "./..."] },
      { "name": "tests", "command": ["go", "test", "-count=1", "./..."] }
    ]
  },
  "files": {
    "AGENTS.md": { "sha256": "...", "managed": false },
    "CLAUDE.md": { "sha256": "...", "managed": false }
  }
}
```

* **`managed: false` (`AGENTS.md`):** tworzony tylko, jeśli nie istnieje; **nigdy** nie jest nadpisywany (nawet z `--force`).
* **`managed: true`:** przy `qakit sync` porównywany z sumą SHA-256 w manifeście — pliki nieedytowane lokalnie aktualizują się czysto (`update`), a zmodyfikowane ręcznie dostają `conflict-skip` (nadpisanie tylko z jawnym `--force`).
* **Flag-first + `--dry-run` + `--plain`:** każda operacja dostępna z flag (pod CI/MCP), z bezpiecznym podglądem bez zapisu na dysk i trybem ASCII (`--plain` / `NO_COLOR`).

---

## 4. Plan realizacji (Fazy i Definition of Done)

### Faza 1: `v0.1.0` — Fundament i bezpieczny cykl życia ✅ *(zrealizowane)*
* [x] Jedna binarka Go (`cobra` + `//go:embed`), czysty `go.mod`.
* [x] Komendy: `qakit doctor`, `qakit init`, `qakit sync` (`--dry-run`, `--force`, `--plain`).
* [x] Manifest `.qakit.json` z SHA-256 i ochroną lokalnych edycji.
* [x] Zasoby `core/`: `qa-quality-gates`, `qa-workflow-routing` oraz 4 role (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`).
* [x] Preset `ai-overlay` + 5 adapterów (`agy`, `claude`, `codex`, `gemini`, `vibe`).
* [x] Testy jednostkowe (`go test -count=2 ./...`), CI (`.github/workflows/ci.yml`) i automatyczny Release (`.github/workflows/release.yml`) na tag `v0.1.0`.

---

### Faza 2: `v0.1.x` — Walidacja w boju i ergonomia CLI ✅ *(zrealizowane)*
> [!IMPORTANT]
> Przed budową kolejnych presetów i MCP skille oraz 4 role powinny przejść realny test na 1–2 projektach, aby wyeliminować zbędne tarcie w procesie.

* [x] **Dogfooding:** uruchomienie `qakit init --preset ai-overlay` na prawdziwym repo QA i na samym `qakit`, korekta treści skilli/ról na podstawie realnych sesji z agentami.
* [x] **`qakit status`:** szybki raport dryfu względem `.qakit.json` (`ok`, `modified`, `missing`, `outdated`) bez ingerencji w dysk (kod wyjścia pod CI).
* [x] **Interaktywny tryb TUI (`huh`):** wywołanie `qakit init` bez flag w TTY otwiera kreator wyboru presetu i adapterów; podanie flag lub brak TTY zachowuje czysty tryb flag-first.
* [x] **Stabilizacja CI:** konfiguracja `.golangci.yml` (schemat v2) oraz przypięcie `golangci-lint-action@v9` (`v2.15`) w `.github/workflows/ci.yml`.

**Definition of Done (v0.1.x):** co najmniej 1 realny projekt używa `ai-overlay`, `qakit status` ma testy jednostkowe, a CI przechodzi zielono na `main`.

---

### Faza 3: `v0.2.0` — Kartridże domenowe i `qakit add` ✅ *(zrealizowane)*
Rozszerzenie silnika o szablonowanie kodowe (pliki startowe + skille domenowe) oraz dopinane moduły.

* [x] **Komenda `qakit add <module>`:** dopinanie modułów do istniejącego `.qakit.json` (z `--dry-run` i deduplikacją).
* [x] **Presety bazowe (kartridże):**
  * **`web-e2e` (Playwright):** 3-warstwowa architektura API, Page Objects, walidacja schematów przez Zod, weryfikacja stanu UI + API, twarde zakazy w skillu (`afterEach` zamiast `try/finally`, zero `waitForTimeout`).
  * **`perf-k6` (Grafana k6):** jeden scenariusz biznesowy + przełączane profile (`smoke`, `load`, `stress`, `spike`, `soak`), `SharedArray` w fazie `init`, kontrola kardynalności tagów URL, twardy zakaz uruchamiania przez agentów profili cięższych niż `smoke`.
  * **`api-only`:** lekki preset wyłącznie pod testy API i walidację kontraktów.
* [x] **Moduły dopinane (`+module`):**
  * **`+ux-wcag`:** deterministyczne testy (`axe-core`, nawigacja klawiaturą, screenshoty z wyłączonymi animacjami) + rola audytora heurystycznego.
  * **`+security-reg`:** testy regresyjne (BOLA/IDOR, BFLA, Mass Assignment, nagłówki i ciasteczka), maskowanie tokenów w logach, twardy *kill switch* blokujący uruchomienie poza białą listą środowisk.
  * **`+ci-pipeline`:** szablony GitHub Actions z bramkami jakości dobranymi pod preset.

**Definition of Done (v0.2.0):** `qakit init --preset web-e2e` oraz `qakit add ux-wcag` generują gotowy, przechodzący bramki projekt w testach integracyjnych na `t.TempDir()`.

---

### Faza 4: `v0.3.0` — Tryb serwera `qakit mcp` ✅ *(zrealizowane)*
Jedna binarka, drugi interfejs — serwer MCP po `stdio` oparty na tym samym silniku `internal/engine`:

* [x] **Resources:** wystawienie osadzonych skilli, ról i dokumentacji presetów bezpośrednio z `assets.FS`.
* [x] **Tools:** wystawienie `qakit_doctor`, `qakit_status`, `qakit_init` (z `dry_run`), `qakit_sync`, `qakit_add` (oraz `qakit_list`, `qakit_diff`, `qakit_remove`).
* [x] **Prompts:** gotowe szablony wywołania ról (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`) z automatycznym dołączeniem kontekstu (`AGENTS.md`).
* [x] **Moduł `+mcp-config`:** generowanie gotowych wpisów konfiguracji `qakit mcp` (`.mcp.json` + skill `qa-mcp-server`) pod obsługiwanych klientów AI.

**Definition of Done (v0.3.0):** `qakit mcp` odpowiada poprawnie na `initialize`, `tools/list`, `resources/list`, `prompts/list` w testach automatycznych po `stdio`.

---

### Patch `v0.3.3` — Poprawki TUI, CI i ról ✅ *(zrealizowane)*
* [x] **TUI gubi podpięte moduły (`huh.MultiSelect`):** naprawić zachowanie zaznaczenia przy `OptionsFunc` + `Value` i dodać prawdziwy test integracyjny przechodzący przez `huh.Form` (bez mockowania kreatora).
* [x] **TUI sprawdza tylko bieżący katalog (`.`):** przenieść wybór `Target directory` na pierwszy krok kreatora i dopiero po nim wczytywać `.qakit.json` z wybranego katalogu (z ostrzeżeniem przy istniejącym manifeście).
* [x] **`ci-pipeline` + `security-reg`:** przekazywać `QAKIT_SEC_ALLOWLIST: ${{ vars.QAKIT_SEC_ALLOWLIST || vars.BASE_URL }}` (oraz `API_BASE_URL` dla `api-only`) w wygenerowanych workflowach CI.
* [x] **Jawne ostrzeżenie przy pomijaniu testów w CI:** dodać krok `::warning::` w workflowach `web-e2e`, `api-only` i `perf-k6`, gdy `vars.BASE_URL` / `vars.API_BASE_URL` nie jest ustawione.
* [x] **Ostrzeżenie dla własnego `CLAUDE.md` / `GEMINI.md`:** raportować `Warnings` w `qakit init` i `qakit status`, gdy plik istnieje bez referencji do `AGENTS.md` (bez zgłaszania fałszywego driftu i bez nadpisywania pliku).
* [x] **Uprawnienia narzędzi w rolach:** zamienić zbyt restrykcyjne `tools: Read, Grep, Glob` w `qa-review` i `qa-ux-auditor` na `disallowedTools: Edit, Write` (zachowując `Bash` i narzędzia MCP przeglądarki przy fizycznej blokadzie edycji plików; `qa-planner` pozostaje `tools: Read, Grep, Glob`).

---

### Patch `v0.4.2` — Hardening bezpieczeństwa i determinizmu ✅ *(zrealizowane)*
* [x] **MCP odrzuca nieznane argumenty:** `DisallowUnknownFields` w `tools/call` i argumentach tooli + `additionalProperties: false` w schematach inputu (literówka `dryRun` zamiast `dry_run` nie zapisuje już plików na dysk). Ujednolicona nazwa `dry_run` w wynikach JSON engine (wcześniej input `dry_run`, output `dryRun`).
* [x] **Kill switch `security-reg` nie autozezwala celu w CI:** usunięty fallback `QAKIT_SEC_ALLOWLIST: ${{ vars... || vars.BASE_URL }}` z workflowów `ci-pipeline` (wycofanie z v0.3.3 — jawna lista jest obowiązkowa). Bez jawnej listy suity security omijają cel inny niż lokalny default (skip + warning zamiast uruchomienia), a z jawną listą niezgodny origin to twardy `KILL SWITCH` (api-only, web-e2e, go-api).
* [x] **Ponowny `init` dziedziczy preset i adaptery z `.qakit.json`:** brak jawnych `--preset` / `--adapters` (CLI, TUI i MCP `qakit_init`) nie przełącza już repo na `ai-overlay`/`all` i nie usuwa plików presetu.
* [x] **`doctor` bez `--check` wymaga narzędzi presetu:** naprawiona mutacja kopii elementu pętli w `runWithRequired` — promocja `optional → required` działa też przy domyślnej liście narzędzi.
* [x] **`ci-pipeline` przypina wersję qakita:** `go install ...@${{ vars.QAKIT_VERSION || 'v0.4.4' }}` zamiast `@latest` — nowe wydanie nie zaświeca CI użytkowników.
* [x] **Playwright bez retry w CI:** `retries: 0` + `--fail-on-flaky-tests` w workflowie i presetowym `AGENTS.md` — flaky test nie przejdzie bramki „green twice" przez ponowienie.

---

### Patch `v0.4.3` — Role wszędzie, twarde ograniczenia i bezpieczny cykl życia ✅ *(zrealizowane)*
* [x] **Role działają we wszystkich 6 adapterach:** `agy`, `codex` i `gemini` dostają teraz każdą rolę potoku jako skill `user-invocable` (`.agents/skills/<rola>/SKILL.md`), więc odwołania z `qa-workflow-routing` (`qa-planner` itd.) zawsze się rozwiązują — tabela adapterów powyżej mówi prawdę.
* [x] **Ograniczenia narzędzi ról przetrwałają translację:** `tools`/`disallowedTools` z frontmatteru ról są tłumaczone dla `vibe` (`enabled_tools`/`disabled_tools`, np. `qa-review` bez `edit`/`write_file`) i `copilot` (`tools:` z aliasami `read`/`search`/`execute`/`todo` z dokumentacji GitHub); `qa-review` nie edytuje już plików poza Claude. Claude zachowuje oryginalny frontmatter.
* [x] **Twarde zakazy deterministyczne, nie tylko w promptach:** zakaz `perf-k6` (agent nigdy nie uruchamia profili cięższych niż `smoke`) egzekwuje kill switch w `k6/profiles.ts` — profile ciężkie niż `smoke` rzucają błąd bez jawnego `-e QAKIT_HEAVY_OK=1` ustawionego przez człowieka/CI (wzorzec `QAKIT_SEC_ALLOWLIST`).
* [x] **Ochrona przed downgrade:** `sync` i `init` odmawiają pracy, gdy `.qakit.json` zostało zapisane przez nowszy qakit (starsza binarka nie cofnie nowszych plików); `status` ostrzega; `--force` i buildy `dev` omijają zabezpieczenie.
* [x] **Rozróżnialne kody wyjścia:** dryf → `2`, konflikty `sync` → `3`, błąd wykonania → `1` (typowany `ExitError`; CI może programowo odróżnić stany).
* [x] **Istniejące projekty:** gdy plik startowy (np. `package.json`) już istnieje z inną treścią, `init` nie nadpisuje go i wyraźnie ostrzega, że zależności/skrypty presetu trzeba dograć ręcznie.

---

### Patch `v0.4.4` — Zgodność protokołu, wersje narzędzi i łańcuch dostaw CI ✅ *(zrealizowane)*
* [x] **perf-k6:** typ `TestUser` zgodny z danymi (`tier` zamiast `role`).
* [x] **doctor:** kontrola `copilot` i wersji Node (23.6+ dla natywnych plików TS); wyniki zawierają `version`/`versionOK`, a brakująca/za stara wersja liczy się do `missingRequired`.
* [x] **MCP:** pełny batch JSON-RPC (wymóg rewizji 2025-03-26) — linia-tablica dostaje jedną odpowiedź batch, batch z samymi notyfikacjami nie dostaje żadnej.
* [x] **Deduplikacja:** `Status`, `Diff` i `reconcile` korzystają z jednej klasyfikacji `computeDrift`; komendy CLI dzielą wydruk tabel plików i ostrzeżeń; porównywanie wersji w jednym `internal/version`.
* [x] **CI:** wszystkie akcje przypięte do pełnych SHA (Dependabot aktualizuje), `macos-latest` w matrycy testów, bramka `govulncheck@v1.1.4`, nowe joby `e2e-runtime` (Playwright 2× + `--fail-on-flaky-tests`) i `k6-runtime` (smoke + negatywny test kill switcha).
* [x] **Release:** cel `linux/arm64`, podpisy Sigstore cosign (keyless) dla `checksums.txt`; szablony `ci-pipeline` też przypięte do SHA i do `v0.4.4`.
* [x] **Dokumentacja:** `CHANGELOG.md`, aktualny diagram roadmapy, manifest repo z adapterem `copilot` i czystą wersją.

---

### Patch `v0.4.5` — Egzekucja bramek zamiast prośby w prompcie ✅ *(zrealizowane)*
* [x] **Moduł `hooks`:** bramki jakości przestają zależeć od promptu — hook PreToolUse blokuje ciężkie profile k6 (`load`/`stress`/`spike`/`soak` bez `QAKIT_HEAVY_OK=1`), hook Stop uruchamia bramki presetu (typecheck + testy; wyłączenie `QAKIT_HOOK_GATES=0`). `.claude/settings.json` pozostaje własnością repo (seedowany raz, ostrzeżenie gdy istniejący plik nie ma bloku `hooks`), skrypty w `.claude/hooks/` są zarządzane przez `sync`.
* [x] **`qakit verify`:** dwie tury bramek presetu („green twice") z raportem per bramka i per tura (`--json`/`--plain`), dedykowany kod wyjścia `4`; narzędzie dostępne też w MCP jako `qakit_verify`.
* [x] **Pełniejszy `security-reg`:** sondy BOLA, BFLA i Mass Assignment sterowane zmiennymi środowiskowymi (`QAKIT_SEC_BOLA_URL`, `QAKIT_SEC_BFLA_URL`/`_METHOD`, `QAKIT_SEC_MA_URL`/`_FIELDS`; skip, gdy nieustawione), wszystkie pod kill switchem `QAKIT_SEC_ALLOWLIST`; szablony node:test, Playwright i Go przepisane.
* [x] **Dogfooding:** moduły zwalidowane na żywo na prawdziwych scaffoldach — api-only: `qakit verify` 4/4 bramki zielone, sondy BOLA/BFLA/MA przeszły na żywym serwerze; perf-k6: kill switch zablokował profil `load` w prawdziwym k6, hooki przepuściły `smoke` i npm. Walidacja w sesji prawdziwego agenta na zewnętrznym repo pozostaje punktem otwartym.

---

### Patche `v0.4.6–v0.4.12` — Szczelności protokołu, uczciwe bramki i weryfikowalne sondy ✅ *(zrealizowane)*
* [x] **v0.4.6:** MCP przyjmuje rezerwowane `_meta` (progressToken, Claude Code), schemat `qakit_verify` deklaruje `type: object`; naprawione joby CI (fixture `.cjs`, `govulncheck@v1.9.0`); `ci-pipeline` przypina wersję qakit z manifestu `.qakit.json` (nadpisanie `vars.QAKIT_VERSION`), a wydania są otagowane, więc pin wskazuje realne wydanie.
* [x] **v0.4.7:** `qakit verify` uczciwy — brak bramek to nie „zielono” (`rounds=0`), `go test -count=1` (bez cache), timeout bramki (`QAKIT_VERIFY_TIMEOUT`); hook Stop respektuje `stop_hook_active` i pomija bramki przy niezmienionym worktree; kill switch k6 łapie wielkość liter/cudzysłowy/JSON, `--vus`/`--duration` i samodzielne `QAKIT_HEAVY_OK`; BOLA/BFLA asertują dokładnie 403/404 z wymaganym tokenem i próbą kontrolną (`QAKIT_SEC_TOKEN`, `QAKIT_SEC_CONTROL_URL`).
* [x] **v0.4.8:** kody wyjścia — `sync --json` i `init` zwracają 3 przy konfliktach (zgodnie z `exit.go`); `sync` nie ostrzega ponownie o zwykłych edycjach plików startowych (init/add zachowuje podpowiedź scalenia); batch MCP z jednym żądaniem zwraca tablicę (JSON-RPC 2.0); w vibe role read-only nie dostają `bash` (brak narzędzia tylko-do-odczytu → rezygnacja z wyszukiwania zamiast utraty gwarancji); doctor wymaga Node 23.6+ tylko od `api-only` (pozostałe presety Node: 18+); `QAKIT_SEC_HEADERS` w Go parsowany jako JSON (wartości z przecinkami nietknięte).
* [x] **v0.4.9:** sygnatura hooka Stop hashuje HEAD + `git diff HEAD` + treść plików untracked (nie tylko nazwy); plik stanu `.qa-gates-state` gitignowany; odczyty env w security-reg przez `||` (puste stringi z Actions); `QAKIT_SEC_TOKEN` z `secrets` w workflow ci-pipeline.
* [x] **v0.4.10:** timeout `verify` zabija całe drzewo procesów (`WaitDelay` + group kill / `taskkill /T`), więc zawieszony `npm`/`npx` nie blokuje MCP; ochrona przed downgrade przeniesiona do `reconcile` (kryje też `add`/`remove`, które dodatkowo zwracają 3 przy konfliktach); ostrzeżenie o przestarzałym matcherze w `.claude/settings.json`; workflow Release czeka na zielone CI dla tagowanego commita przed publikacją.
* [x] **v0.4.11:** kill switch k6 przepisany na allowlistę na polu `tool_input.command`; `qakit verify` dla `ai-overlay` zwraca `passed: false` z `rounds: 0` w JSON.
* [x] **v0.4.12:** poprawiony endpoint oczekiwania na CI w `release.yml` (`actions/runs?head_sha=...`); `verify` bez wyścigu na `cmd.Process` + Win32 Job Object na Windowsie; `block-heavy-k6.sh` z obsługą łańcuchów powłoki (`&&`/`;`/`env`/`npx`/`bash -c`), cudzysłowów i `set -f`; uzupełnione `AGENTS.md` i `README.md`.

---

### Wydanie `v0.5.0` — Rozbudowa istniejących skilli, Biome, WCAG 2.2 AA i sond OWASP ✅ *(zrealizowane)*
* [x] **`web-e2e`:** `tests/auth.setup.ts` (`storageState` przez API), fixture `src/fixtures/test.ts` (zero `pageerror` i `5xx` w tle), `video: "retain-on-failure"`, Biome (`npm run lint`) w scaffoldzie, CI, hookach i `qakit verify`.
* [x] **`api-only`:** RFC 7807 `ProblemDetailsSchema`, `scripts/openapi-drift.ts` (`npm run openapi:check`), reguły idempotencji i współbieżności (`Idempotency-Key`, `ETag`/`If-Match`), Biome.
* [x] **`perf-k6`:** `setup()`/`teardown()`, checki biznesowe w `check()`, eksport metryk `handleSummary` + `scripts/check-baseline.mjs` (`npm run baseline:check`), Biome.
* [x] **`go-api`:** `t.Context()` + jawny timeout klienta HTTP, `testing.F` (fuzz) + `testing.B` (benchmark), automatyczny `golangci-lint` w `qakit verify` gdy obecny `.golangci.yml`.
* [x] **`security-reg`:** CORS (refleksja `Origin` + credentials), statyczny skan sekretów w testach, opcjonalne sondy JWT `alg:none`, SSRF i Rate Limiting (`429`).
* [x] **`ux-wcag`:** upgrade do WCAG 2.2 AA (`wcag22aa`), test reflow przy `320px` (WCAG 1.4.10) oraz `forcedColors: "active"`.
* [x] **Konfigurowalne bramki `verify.gates` w `.qakit.json`:** `qakit verify` i hook `Stop` dla `ai-overlay` obsługują własne komendy bramek projektu (dogfooding w samym repo `qakit`).
* [x] **Zewnętrzny overlay zespołowy (`--overlay <path-or-git>`):** nakładanie firmowych `skills/`, `agents/`, `files/` i `managed/` ponad wbudowany `core/` (ścieżka lokalna lub repo Git z `#ref`), pełny `sync` z SHA-256.
* [x] **Moduł `+git-hooks`:** niezależne od IDE/CLI hooki `.githooks/pre-commit` (skan sekretów + `qakit status`) i `.githooks/pre-push` (`qakit verify`) z automatycznym `0755` i zakazem `--no-verify`.

### Patch `v0.5.1` — Pełniejsze testy WCAG 2.2, fix `storageState`, retry rename na Windowsie i porządki ✅ *(zrealizowane)*
* [x] **`ux-wcag`:** zrównanie `qa-ux-auditor` do WCAG 2.2 AA; `a11y.spec.ts` z `QAKIT_A11Y_ROUTES`, testem Focus Not Obscured (2.4.11), Target Size `24×24` px (2.5.8) i integracją z fixture `pageerror`/`5xx`.
* [x] **`web-e2e` & `git-hooks`:** fix pierwszego uruchomienia `storageState` w `playwright.config.ts`; rozszerzone wzorce sekretów w `.githooks/pre-commit`.
* [x] **Stabilność i jakość:** retry atomowego `os.Rename` na Windowsie, rozszerzone testy jednostkowe (overlay, diff, doctor probes, verify, MCP), jedno źródło prawdy dla etykiet TUI, wstrzykiwane opcje testowe bez globalnych `var`, podział `internal/mcp/tool_schemas.go` / `tools.go`.

---

### Faza 5: `v0.6.0` — Kolejne stosy domenowe ✅ *(zrealizowane)*
* [x] **Nowe kartridże domenowe:** `go-api` (v0.4), `vitest`, `pact` (Consumer-Driven Contract Testing), `llm-evals` (deterministyczna + rubricowa ewaluacja promptów/agentów/RAG), `qa-tooling` (szablon wewnętrznych narzędzi QA).
* [x] **Adapter `copilot`:** generowanie plików pod GitHub Copilot (`.github/copilot-instructions.md`, `.github/agents/*.agent.md`, współdzielone `.agents/skills/`).
* [x] **Zewnętrzny overlay firmowy:** ładowanie dodatkowych skilli/ról/plików z lokalnego katalogu lub prywatnego repo Git zespołu (`--overlay <path-or-git>`).

---

### Wydanie `v0.7.0` — MCP `2026-07-28`, realny `llm-evals`, lockfile overlaya i ergonomia `verify` ✅ *(zrealizowane)*
* [x] **MCP `2026-07-28`:** bezstanowy protokół (`server/discover`, `resultType`, `ttlMs`/`cacheScope`, `_meta`), współbieżna obsługa żądań, streaming `notifications/progress` oraz anulowanie (`notifications/cancelled` zabijające drzewo procesów bramki).
* [x] **Realny harness `llm-evals`:** adaptery OpenAI-compatible, Anthropic i custom HTTP, jawne progi jakości (`EVAL_MIN_PASS_RATE`, `EVAL_MIN_MEAN_SCORE`, `EVAL_MAX_P95_LATENCY_MS`), raporty `eval-report.json` / `eval-report.md` i `npm run eval:live` testowany w CI.
* [x] **Lockfile overlaya (`.qakit.overlay.lock`):** przypięcie zdalnego overlaya do SHA commita, offline cache po `(source, commit)`, pruning starych klonów, zgoda sieciowa (`--yes` w CI, brak sieciowego klonowania w MCP) oraz `qakit overlay update`.
* [x] **Ergonomia `qakit verify` i `qakit init`:** strumieniowe logi na `stderr`, `--fail-fast`, `--gate <name>`, raporty `--junit` i `--sarif`, obsługa Ctrl-C (kod `130`), sugestia presetu przy `init` (suggest-only) oraz per-directory mutex w silniku.
* [x] **Autorytatywny kill switch w `perf-k6`:** egzekwowany w skrypcie k6 przez `assertAgentLoadLimits(exec.test.options, __ENV)` (VU, stage'e, łączny czas, iteracje) + testy fuzz (`testing.F`) i matryca CI `preset-matrix` dla wszystkich 9 presetów.

---

### Wydanie `v0.8.0` — Dystrybucja bez Go (Homebrew, Scoop, Winget) ✅ *(zrealizowane)*
* [x] **Generator manifestów w czystym Go (`internal/packaging/`):** generuje `qakit.rb` (Homebrew macOS/Linux amd64/arm64), `qakit.json` (Scoop z `checkver`/`autoupdate`) oraz pakiet `qakit-winget-manifests.zip` (Winget Schema `1.10.0` portable `qakit.exe`) bezpośrednio z `checksums.txt`.
* [x] **Integracja w `.github/workflows/release.yml`:** automatyczne dołączanie manifestów do każdego GitHub Release oraz opcjonalny push do repozytoriów tap/bucket (`HOMEBREW_TAP_REPO`, `SCOOP_BUCKET_REPO`).

---

### Wydanie `v0.9.0–0.9.1` — Szablony planów testów, `config/` w presetach JS/TS i hardening overlayów ✅ *(zrealizowane)*
* [x] **Wersjonowany szablon planów testów (`docs/test-plans/TEMPLATE.md`):** core asset (`managed: false`) ze spójną identyfikacją scenariuszy (`CP-*`, `NB-*`, `SD-*`) między `qa-planner`, `qa-writer` i `qa-review`.
* [x] **Standaryzacja presetów JS/TS:** katalog `config/` (`config/env.ts`), `scripts/`, `.env.example`, `npm-check-updates` (`deps:check`/`deps:update`), aktualizacja zależności i rozszerzony `ux-wcag` (WCAG 2.2 AA, EAA/ADA/Section 508 scorecard).
* [x] **Bezpieczeństwo overlayów (`v0.9.1`):** zamknięty `fs.FS` z `lstat` każdego komponentu ścieżki odrzucający symlinki i pliki specjalne przed zapisem czegokolwiek.

---

### Wydanie `v0.10.0` — Preset `python-pytest`, moduł `bug-triage`, `overlay status` i porządki w silniku ✅ *(zrealizowane)*
* [x] **Preset `python-pytest`:** Python 3.11+ (`pytest`, `ruff`, `mypy --strict`, `httpx`), detekcja z `pyproject.toml`/`pytest.ini`, bramki `qakit verify`, `ci-pipeline`, `hooks` i wymaganie `python` w `qakit doctor`.
* [x] **`qakit overlay status [--check]`:** odczyt stanu pinu i cache’u (offline domyślnie), a z `--check` read-only `git ls-remote` (kod wyjścia `2`, gdy upstream ma nowszy commit, bez modyfikacji lockfile’a).
* [x] **`qakit doctor` dla `git-hooks`:** ostrzeżenie, gdy moduł `git-hooks` jest podpięty, a lokalnie nie ustawiono `git config core.hooksPath .githooks`.
* [x] **Moduł `+bug-triage`:** rola `qa-triage` (`disallowedTools: Edit, Write`), skill `qa-bug-triage` (5-krokowa pętla RCA → red test → minimalny fix → `qakit verify` 2× → `qa-review`) oraz szablon `docs/bug-reports/TEMPLATE.md`.
* [x] **Refaktor `internal/engine/`:** wydzielenie niezależnych podpakietów `dirlock`, `overlay` i `verify` za cienką fasadą w `internal/engine`.

---

### Wydanie `v1.0.0` — Stabilne kontrakty, `security-reg` dla Python/LLM i pełny hardening ✅ *(zrealizowane)*
* [x] **Kontrakty i dokumentacja `v1.0.0`:** `docs/CONTRACTS.md` (CLI exit codes, `.qakit.json`, `.qakit.overlay.lock`, `qakit mcp`) oraz `docs/OVERLAYS.md`.
* [x] **Offline’owy tool MCP `qakit_overlay_status`** i rozszerzenie `security-reg` na `python-pytest` oraz `llm-evals` (guardrails + prompt injection).
* [x] **Zaostrzone skille i hardening silnika/CLI/MCP:** anty-slopowe checki Tier-1 w `qa-review`, higiena danych/czasu, same-FS cache overlayów, atomowy `OverlayUpdate`, obsługa tagów anotowanych, ograniczenie bufora `verify` i pełne pokrycie regresyjne.

---

### Wydanie `v1.1.0` — Skaner `qakit audit`, Copilot hooks i meta-evals skilli ✅ *(zrealizowane)*
* [x] **Skaner „cichych skipów” i wygasających waiverów (`qakit audit` / `qakit_audit`):** deterministyczny, offline’owy skaner (`internal/engine/audit`) wykrywający nieudokumentowane `test.skip`/`it.only`/`describe.fixme`/`xit`, `t.Skip`, `@pytest.mark.skip`/`pytest.skip`, `continue-on-error: true`, `//nolint`, `eslint-disable`/`biome-ignore`, `@ts-expect-error`/`@ts-ignore`, `# noqa`/`# type: ignore` oraz weryfikujący sąsiednie adnotacje `qakit-waiver: owner=... expires=YYYY-MM-DD reason="..."` (wygasłe lub niepełne waivery zwracają kod wyjścia `2`).
* [x] **Rozszerzenie modułu `hooks` o GitHub Copilot (`.github/hooks/qakit.json`):** deterministyczny kill switch k6 (`preToolUse` z decyzją JSON `permissionDecision: "deny"`) oraz bramki `sessionEnd` dla adaptera `copilot`, obok obecnych hooków Claude Code.
* [x] **Meta-evals skilli `qakit` (`assets/skill_evals_test.go`):** 6-testowa deterministyczna suita regresji samych skilli i ról `qakit` (*activation-positive*, *activation-negative/routing*, *collision*, *contract*, *safety* — m.in. Approval Gate w `qa-review`, read-only w `qa-planner`/`qa-review`/`qa-triage`/`qa-ux-auditor` oraz kill-switche `QAKIT_HEAVY_OK`/`QAKIT_SEC_ALLOWLIST`, *persistence*) uruchamiana w każdym CI i `go test ./...`.

### Wydanie `v1.2.0` — Audit dla starego kodu, flaky gates, podpisane overlaye i hardening ✅ *(zrealizowane)*
* [x] **Baseline audytu (`qakit audit --write-baseline`, `.qakit.audit-baseline.json`):** wdrożenie na repozytorium z długiem bez setek waiverów — odciski po pliku, regule i znormalizowanej linii (bez numerów linii), audit blokuje tylko nowe znaleziska i raportuje spłacone wpisy, żeby baseline wyłącznie malał.
* [x] **SARIF z audytu (`qakit audit --sarif`) i opcjonalny upload do GitHub code scanning:** znaleziska jako błędy w pliku:linii, aktywne waivery i baseline jako wyciszenia z uzasadnieniem; w `ci-pipeline` włączane zmienną `QAKIT_CODE_SCANNING=true`.
* [x] **Job `qakit` we wszystkich workflow `ci-pipeline`:** `qakit status` + `qakit audit` w każdym z 10 presetów (wcześniej tylko `status` w presecie domyślnym).
* [x] **Wykrywanie niestabilnych bramek (`flakyGates`):** bramka zielona w jednej rundzie i czerwona w drugiej jest zgłaszana jako flaky — sygnał do stabilizacji testu, nie do zmiany logiki.
* [x] **Podpisane commity overlayu (`overlayRequireSigned`):** opcjonalne `git verify-commit` (GPG/SSH) przy pobraniu i trafieniu w cache.
* [x] **Hardening bezpieczeństwa:** zarządzane ścieżki nie podążają za symlinkami (zapis/usuwanie/odczyt poza repo), a `qakit_verify` przez MCP uruchamia tylko własne bramki zgodne z `HEAD`.
* [x] **Ergonomia CLI:** wyrównanie kolumn według szerokości wyświetlania (emoji bez selektora wariantu) i automatyczny tryb ASCII, gdy stdout nie jest terminalem.
* [x] **Dogfooding:** repozytorium `qakit` przechodzi własny `qakit audit` w CI, a workflow (repo + szablony) są sprawdzane przez `actionlint`.

---

### Wydanie `v1.3.0` — `qakit check`, ratchet, lying-test audit, kwarantanna, telemetria lokalna i nowe moduły ✅ *(zrealizowane)*
* [x] **Skaner `qakit audit` nowej generacji:** reguły *lying tests* (`tautology-assert`, `empty-catch`, `empty-test`, `runner-weakening`), `--ratchet` (ochrona progów pokrycia, baseline'u i waiverów vs `HEAD`/`--since`), `qakit-optin` dla testów konfiguracyjnych, `--since <ref>`, `--prune-baseline`, `--expiring-within <days>` (wczesne ostrzeżenia CLI/JSON/SARIF) oraz pełny lekser JS/Python.
* [x] **Jedna komenda `qakit check` & MCP `qakit_check`:** `doctor` + `status` + `audit` + `verify` w jednym przebiegu ze wspólnym kodem wyjścia, JSON, połączonym SARIF 2.1.0 oraz podsumowaniem Markdown (`--summary` / `--github-summary` dla `$GITHUB_STEP_SUMMARY`).
* [x] **Ergonomia i diagnostyka CLI:** `qakit explain [rule]` (+ MCP `qakit_explain`), `qakit report` (lokalna, opt-in telemetria `.qakit/history.jsonl` przez `--record`, zero sieci), `qakit upgrade --check` (offline porównanie wersji binarki vs `.qakit.json` + ostrzeżenie w `doctor`), `qakit doctor --fix` / `[OUTDATED]`, `qakit list --verbose`, `qakit uninstall [--clean-hooks]` oraz `qakit overlay init <dir>`.
* [x] **Nowe moduły i role:** moduły `+test-data`, `+flaky-quarantine` (`.qakit.quarantine.json` zintegrowane z `qakit verify`), `+mutation` (Stryker/mutmut/gremlins), `+contract-openapi` (Schemathesis/Dredd); role read-only `qa-flaky-hunter`, `qa-test-gap` i `qa-security-auditor` (`+security-reg`); hook `protect-qa-config.sh` i `.agents/hooks.json` dla Antigravity; `Target Acceptance` w `qa-quality-gates`/`qa-review`.
* [x] **Python, CI i dystrybucja:** wsparcie `uv`/Poetry/`.venv` (`internal/pyenv`), `actions/setup-python@v6` (Node 24), autouzupełnianie powłoki `qakit completion` w formule Homebrew oraz szeroki hardening bezpieczeństwa i stabilności.

---

---

### Wydanie `v1.4.0` — Wsparcie dla monorepo ✅ *(zrealizowane)*
* [x] **Pole `workspaces` w `.qakit.json` roota:** lista globów względem roota (np. `["services/*", "packages/*"]`), walidowana jak ścieżki managed (odrzucane `..`, ścieżki absolutne, symlinki). Puste pole = auto-discovery: skan do głębokości 3 z pominięciem `.git`/`node_modules`/`vendor` itp., zbierające katalogi z własnym `.qakit.json`.
* [x] **`--recursive` dla `status`, `audit`, `verify` i `check`:** root + każdy workspace z osobnym per-directory lockiem (root bez locka — uniknięcie self-deadlocku na niereentrantnym mutexie); agregacja wyników per workspace, exit code = najgorszy z wyników (drift `2`, audit `2`, verify `4`). `--json` zwraca agregat `{"root", "workspaces": [...]}`. Dla `check --recursive` uruchamiany jest pełny potok (doctor+status+audit+verify) per workspace; `--sarif`/`--summary`/`--record` są w tym trybie wyłączone.
* [x] **`sync --recursive` i `init --recursive` (propagacja do workspace'ów):** `sync --recursive` uruchamia sync per workspace z konfiguracją dziedziczoną z własnego `.qakit.json` każdego workspace (root nigdy nie narzuca swojego presetu); konflikty agregowane, exit `3`. `init --recursive` inicjuje tylko katalogi pasujące do globów `workspaces`, które nie mają jeszcze `.qakit.json` (istniejące są skipowane z komunikatem „use sync”); wymaga jawnych globów — auto-discovery celowo wyłączone dla init. Preset/adaptery/moduły z flag CLI stosują się jednolicie do wszystkich nowo inicjowanych workspace'ów.
* [x] **Hardening przed wydaniem:** symlink na dowolnym komponencie ścieżki workspace'u jest pomijany (glob `link/*` nie wychodzi poza repo); kwarantanna `.qakit.quarantine.json` ograniczona do 30 dni, przez MCP tylko wpisy z `HEAD`, objęta `--ratchet` i hookiem `protect-qa-config.sh`; ratchet waiverów liczy bazę tym samym skanerem; poprawne kody wyjścia `init/sync --recursive` (także z `--json`).
* [x] **Testy:** globy, auto-discovery, odrzucenie ucieczki poza root, pomijanie symlinków, agregacja driftu/findings/gates/stages per workspace, sync z własnym presetem per workspace, konflikty + `--force`, init tylko dla missing workspace'ów.

### Patch `v1.4.1` — Hooki fail-closed i `.env` w presetach ✅ *(zrealizowane)*
* [x] **Hooki nie przepuszczają bez `qakit`:** `.githooks/pre-commit`, `.githooks/pre-push` i hook Stop `qa-gates.sh` blokują z instrukcją instalacji, gdy `qakit` nie ma w `PATH`; `qakit doctor` wymaga binarki przy modułach `git-hooks`/`hooks`.
* [x] **`.env` w presetach:** `llm-evals` (`npm run eval:live` ładuje `.env`, `npm test` offline) i `perf-k6` (`npm run smoke` przekazuje do k6 tylko `BASE_URL`, `baseline:check` czyta `K6_MAX_REGRESSION_RATIO`).
* [x] **Standardy JS/TS:** `@clack/prompts` dla CLI i menu, `@faker-js/faker` z jawnym seedem dla danych losowych (z ograniczeniami k6 w `perf-k6`).

---

### Wydanie `v1.5.0` — Cursor + OpenCode, `init --install`, standardy TS w presetach ✅ *(zrealizowane)*
* [x] **Adaptery `cursor` i `opencode`:** `cursor` — `AGENTS.md`, `.agents/skills/` i `.cursor/agents/<rola>.md` z `readonly: true` dla ról tylko do odczytu (decydowane fail-closed z `tools`/`disallowedTools`); `opencode` — `.opencode/skills/`, `.opencode/agents/<rola>.md` (`mode: subagent`) i blok `permission` tłumaczący allow/denylisty. `qakit doctor` zyskał sondy runtime obu klientów.
* [x] **`qakit init --install`:** `npm install` po wygenerowaniu scaffoldu (plus `npx playwright install chromium` dla `web-e2e`), skip z notą gdy preset nie ma `package.json`, nigdy na `--dry-run`; `--recursive` respektuje per workspace.
* [x] **Ujednolicone presety JS/TS:** `scripts/menu.ts` (`npm run menu`) i `scripts/clean.ts` (`npm run clean`) z `tsx` jako devDependency w `api-only`, `llm-evals`, `pact`, `perf-k6`, `qa-tooling`, `vitest`, `web-e2e`; kompletne szablony `.gitignore` (w tym `go-api` i `python-pytest`) ignorują artefakty QA.
* [x] **Jakość i dokumentacja:** bramka 80% pokrycia w CI bez dodatkowego czasu (profil jedzie na istniejącym przebiegu), `golangci-lint` dla każdego presety z bramkami kodu gdy repo ma `.golangci.yml`, test kontraktu dokumentacji (adaptery + wersja), naprawa `verify --recursive` dla workspace'ów bez bramek (`-> nothing verified`).

### Wydanie `v1.6.0` — 12 klientów, quarantine, extends (schema v2), --since/--shard ✅ *(zrealizowane)*
* [x] **Adaptery `zed`, `windsurf`, `cline`, `aider`:** 12 klientów łącznie; `zed`/`windsurf`/`cline` czytają `AGENTS.md` natywnie (bez duplikatu pliku reguł), `aider` dostaje `CONVENTIONS.md` + `.aider.conf.yml`; sondy `doctor` dla `zed`, `windsurf`, `aider`.
* [x] **`qakit quarantine`:** `list`/`add`/`remove`/`prune` dla `.qakit.quarantine.json` (walidacja jak `verify`, `--yes` poza TTY, celowo poza MCP).
* [x] **`--recursive` dla `diff` i `report`:** pełna parytetność monorepo (`diff` wychodzi 0 przy drifcie jak single-repo; `report` traktuje brak historii jako `exists=false`); narzędzie MCP `qakit_report` (read-only, `last` 1..500) odsłania trendy flaky/kwarantanny agentom.
* [x] **CI bez regresji kosztu:** progi pokrycia per pakiet (adapter ≥98, engine/verify ≥90, lockfile ≥89, engine ≥82, cli ≥74, manifest ≥77) zamiast jednej globalnej średniej; preset-matrix w trybie smoke (`--rounds 1 --fail-fast`), pełny green-twice w dedykowanym jobie `preset-full` (web-e2e).
* [x] **`verify --shard i/n` + `--changed <rev>`:** pozycyjny podział listy bramek na N jobów (suma shardów = pełna lista, `skippedGates`/`gatesFrom` w JSON) oraz selekcja bramek po globach `paths` vs `git diff`; odmowa kombinacji z `--gate`/`--record`, poza MCP.
* [x] **Dziedziczenie konfiguracji monorepo (`"extends"`, schema v2):** workspace wskazuje przodka (`".."`), własne `verify.gates` wygrywają, `audit.exclude` to deduplikowana unia łańcucha; provenance w `status --json` (`inheritance`) i `verify --json` (`gatesFrom`); MCP sprawdza committed-at-HEAD także manifest-źródło; naprawa: `sync` przestał gubić `workspaces`/`extends`.
* [x] **Testy i dokumentacja:** docs-contract pilnuje też tabele presetów/modułów README, listę komend i słownik adapterów w AGENTS.md; fuzz `ResolveInheritance` i walidacji `extends`; ROADMAP z sekcjami v1.5.0/v1.6.0.

### Wydanie `v1.6.1` — poprawki dziedziczenia `extends` ✅ *(zrealizowane)*
* [x] **`audit.exclude` przodka zakotwiczone w jego katalogu:** wpisy wielosegmentowe są przeliczane na workspace (`api/gen` → `gen`, `packages/*` → `*`) albo pomijane, gdy wskazują inne miejsce monorepo; nazwy jednosegmentowe bez zmian.
* [x] **Łańcuch `extends` dłuższy niż 16 ogniw to błąd** (zamiast cichego obcięcia); przodek w katalogu głównym systemu plików (`/`, `C:\`) akceptowany; `status` pokazuje `(none)` zamiast pustego źródła.

### Wydanie `v1.7.0` — SDET workflow, anty-wzorce E2E, `qakit trace` i zbiorcze raporty monorepo ✅ *(zrealizowane)*
* [x] **7 nowych reguł `qakit audit` + `--explain` + `audit.disable`:** `hard-sleep`, `forced-action`, `fragile-selector`, `debug-leftover`, `insecure-client`, `hardcoded-secret`, `prod-url-in-test` z pełnym `qakit explain`, jednolinijkowym `--explain`, selektywnym wyłączaniem w `.qakit.json` (`audit.disable`, dziedziczonym przez `extends`) oraz ochroną w `--ratchet` (w tym **test-count ratchet** wykrywający ciche usuwanie testów).
* [x] **Traceability (`qakit trace` + MCP `qakit_trace` + `qakit check --trace`):** weryfikacja pokrycia scenariuszy `CP-*`/`NB-*`/`SD-*` między `docs/test-plans/` a kodem testów (wykrywanie brakujących i osieroconych ID).
* [x] **Diagnostyka SDET w `qakit report` & `qakit doctor --env`:** trend czasu wykonania per gate (`p50`/`p95`/regresja `> +30%`), parser JUnit XML dla granularnych flaky/najwolniejszych test case'ów (`--junit` / MCP `junitPaths`), statyczna piramida testów (`--pyramid` / MCP `pyramid`) oraz walidacja `.env.example` bez wypisywania wartości (`doctor --env`).
* [x] **Zbiorczy SARIF / JUnit w trybie `--recursive`:** pojedynczy raport dla całego monorepo w `audit --recursive --sarif`, `verify --recursive --junit/--sarif` i `check --recursive --sarif/--junit`.
* [x] **Nowe moduły i higiena:** `visual-regression`, `network-mocking`, `ci-diagnostics` (14 modułów), rozszerzony `test-data` (kontrola czasu i izolacja workerów), protokół **Bug vs. Spec/UI Change Gate** w `qa-triage`/`qa-bug-triage` oraz osobny workflow `.github/workflows/ci-macos.yml`.

### Wydanie `v1.8.0–1.8.1` — `mobile-e2e`, `qakit gen`/`watch`/`mutation`, `--tags`, Allure 2 i Playwright `1.66` ✅ *(zrealizowane)*
* [x] **Preset `mobile-e2e` (11 presetów):** Appium/WebdriverIO + Maestro z deterministyczną walidacją strukturalną `flows/*.yaml` (bez wymogu fizycznego urządzenia w CI).
* [x] **`qakit gen` (+ MCP `qakit_gen`) i `qakit watch`:** generowanie `test`/`page`/`fixture`/`data` dla aktywnego presetu oraz lokalna pętla deweloperska z debouncingiem.
* [x] **`qakit mutation run --threshold` (exit `5`) & `verify/check --tags`:** bramka mutation score (Stryker/mutmut/gremlins) oraz filtrowanie bramek po tagach w `.qakit.json`.
* [x] **`audit`, `report` i Playwright `1.61–1.66` (`v1.8.1`):** cross-file reguły `duplicate-test` i `missing-timeout`, detekcja cichych `retries > 0` w `runner-weakening`, `audit --prune-expired`, `report --allure <dir>` (Allure 2), `report --compare <N>`, konfigurowalne progi `report.pyramid`, `explain <preset|module>`, Aria Snapshots/WebP/WebAuthn/`failures-only` w skillach oraz sondy `doctor` (`bun`, `pact`, `stryker`/`mutmut`/`gremlins`, `allure`).

---

### Wydanie `v1.11.0` — `qakit init` zakłada repozytorium Git, `web-e2e` jako ESM ✅ *(zrealizowane)*
* [x] **`qakit init` + Git (`internal/engine/gitinit.go`):** świeży katalog dostaje `git init -b main` i jeden commit inicjalny z plikami zapisanymi przez init oraz `.qakit.json` (ignorowane ścieżki nigdy nie są wymuszane, brak tożsamości → jawna tożsamość zapasowa `qakit <qakit@localhost>` z ostrzeżeniem, brak gita → pominięcie zamiast błędu), dzięki czemu `verify --changed/--since`, `audit --since` i `watch` nie startują od „unknown revision”.
* [x] **Guardy i raportowanie:** katalog wewnątrz istniejącego drzewa roboczego jest nietknięty (żadnych repo zagnieżdżonych), `git-hooks` ustawia `core.hooksPath=.githooks`, `--dry-run` tylko planuje, `--no-git` wyłącza, `--json` raportuje blok `git`, a MCP `qakit_init` przyjmuje `git` (domyślnie `false`).
* [x] **`web-e2e` jako ESM (`assets/presets/web-e2e/files/package.json`):** `"type": "module"` jak w pozostałych presetach JS/TS.

### Wydanie `v1.12.0` — `qa-pipeline` core orchestrator skill ✅ *(zrealizowane)*
* [x] **Core skill `qa-pipeline` (`assets/core/skills/qa-pipeline/SKILL.md`):** pojedynczy punkt wejścia uruchamiający 4-etapowy łańcuch QA (`qa-planner` → `qa-writer` → `qa-refactor` → `qa-review`) we wszystkich 12 adapterach i presetach, z automatycznym routingiem wyjątków (`qa-bug-triage`, `qa-flaky-hunter`, Fast-Track), bramkami `qakit audit` / `qakit verify` (2x green) i niezależnym `qa-review` + Approval Gate.

---

### Wydanie `v1.13.0` — enterprise presety, blokowy `audit`, PR workflow i UX ✅ *(zrealizowane)*
* [x] **3 nowe presety (15 łącznie):** `java-junit` (Java 17 + JUnit 5 + REST Assured + Maven), `dotnet-playwright` (.NET 8 + xUnit + Playwright .NET) oraz `python-playwright` (Python 3.11+ + `pytest-playwright` + `ruff`/`mypy`) z integracją `detect`, `doctor`, `verify` i CI.
* [x] **Blokowe reguły anti-slop w `qakit audit` (`internal/engine/audit/blocks.go`):** `assertion-free-test`, `weak-only-assert` i wieloliniowy `swallowed-error` dla JS/TS, Go i Pythona (z `explain` i SARIF).
* [x] **UX, PR i generatory:** pogrupowane `qakit --help`, sugestie modułów w `qakit init`, `qakit trace --since <ref>` (i osierocone ID failujące domyślnie), `qakit check --pr-comment <path>` oraz rozszerzone `qakit gen` (`screen` + `web-scraping`/`mobile-e2e`/`llm-evals`/`pact`).

---

### Wydanie `v1.14.0` — `java-playwright`, audyt Java/C#, multi-CI i supply-chain ✅ *(zrealizowane)*
* [x] **Nowy preset `java-playwright` (16 łącznie):** Java 17 + JUnit 5 + Playwright Java (Page Objects, `BrowserContext` per test, deterministyczny stub `HttpServer`, detekcja z `pom.xml`/`build.gradle*`).
* [x] **`qakit audit` dla `.java` i `.cs`:** pełne reguły liniowe, blokowe (`assertion-free-test`, `weak-only-assert`, `swallowed-error`) oraz zliczanie testów w ratchetcie.
* [x] **Multi-CI & pełny `qakit gen`:** dedykowane GitHub Actions dla 5 nowych presetów, warianty `.gitlab-ci.yml` i `azure-pipelines.yml` w `ci-pipeline`, oraz `gen test` dla wszystkich 13 presetów kodowych.
* [x] **Supply-chain i automatyzacja wydań:** SPDX SBOM + `actions/attest-build-provenance` w `release.yml` oraz `cmd/bump-version`.

---

### Backlog (na później — `v1.15.0+`)
* [x] **Rozszerzenie `qakit radar` o Maven / NuGet:** skanowanie najnowszych wersji artefaktów w `pom.xml.tmpl` / `pom.xml` (Maven Central) i `*.csproj.tmpl` / `*.csproj` (NuGet v3) oraz zapytań OSV.dev (`Maven` / `NuGet`).

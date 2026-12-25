# Справочник

Локальная разработка, полный список команд и Makefile-таргетов, семантика
ранжирования, релиз-процесс и файлы, которые правятся руками, — для
мейнтейнера и контрибьюторов. Общее описание проекта и рекомендуемый способ
установки — в [README.md](../README.md); альтернативные способы установки —
ниже.

- [Альтернативные способы установки](#альтернативные-способы-установки)
- [Локальная разработка](#локальная-разработка)
- [Onboarding record](#onboarding-record)
- [Команды](#команды)
  - [Семантика score, quality и tier](#семантика-score-quality-и-tier)
  - [Feedback (экспериментально, по умолчанию выключено)](#feedback-экспериментально-по-умолчанию-выключено)
  - [Bash completion](#bash-completion)
- [Makefile](#makefile)
  - [Семантика Q/P и utility](#семантика-qp-и-utility)
  - [Настройка mixed utility](#настройка-mixed-utility)
  - [Offline local release](#offline-local-release)
  - [Winget submission](#winget-submission)
  - [Scoop bucket](#scoop-bucket)
  - [Demo GIF](#demo-gif)
- [Что правится руками](#что-правится-руками)

### Альтернативные способы установки

Основной путь для каждой платформы — в README.md. Здесь — то, что не влезло в
одну команду.

**winget** (Windows) — `winget install MikcleGrok.openrouter-model-tracker`,
затем `openrouter-model-tracker tui` (winget разрешает только один alias на
установщик, поэтому здесь нет короткого `omt` — только полное имя).
На момент написания PR в `microsoft/winget-pkgs` ещё не смёржен (ждёт CLA и
ревью модератора, статус — [PR #433872](https://github.com/microsoft/winget-pkgs/pull/433872));
команда заработает после публикации. winget-установка не запускает `.exe`
напрямую, поэтому SmartScreen-предупреждение не показывается — в отличие от
ручной установки ниже.

**Windows без пакетного менеджера** — zip-архив из
[GitHub Releases](https://github.com/MikcleGrok/openrouter-model-tracker/releases):

```powershell
Invoke-WebRequest https://github.com/MikcleGrok/openrouter-model-tracker/releases/download/v1.19.0/openrouter-1.19.0-windows-amd64.zip -OutFile openrouter.zip
Expand-Archive openrouter.zip -DestinationPath .
.\openrouter.exe tui
```

(чтобы запускать просто `openrouter-model-tracker`, переименуйте `openrouter.exe`
в `openrouter-model-tracker.exe` и положите в любой каталог из `PATH`; TUI
рассчитан на Windows Terminal. Бинарник не подписан, поэтому при первом запуске
SmartScreen покажет предупреждение — это ожидаемо, жмите «Подробнее» →
«Выполнить в любом случае». Alias `omt` этим путём не создаётся — используйте
`openrouter-model-tracker`)

**Сборка из исходников** (macOS/Linux/Windows) — `go build -o openrouter
./cmd/openrouter` (Windows: `-o openrouter.exe`), нужен [Go](https://go.dev)
1.26.10+. На macOS/Linux также доступен `git clone ... && cd ... && make
install` — подробности (`PREFIX`/`BINDIR`, локальный disposable tap для
разработки) в разделе «Локальная разработка» ниже.

### Локальная разработка

Этот раздел — не для обычной установки, а для мейнтейнера и контрибьюторов
этого репозитория: локальный disposable dev-tap без публикации на GitHub,
используемый только внутри существующего checkout, чтобы проверить
`make homebrew-reinstall`/`verify-release` перед реальным релизом.

Формула `openrouter-devtap` не редактируется руками и не хранится как
отдельно поддерживаемый файл — она целиком рендерится из in-repo шаблона
(`render_formula()` в `scripts/sync-homebrew-formula.sh`) при каждом вызове,
поэтому не может незаметно разойтись с этим репозиторием. `make
sync-homebrew-formula` требует exact `vMAJOR.MINOR.PATCH` tag, вычисляет его
commit через Git и атомарно перезаписывает файл формулы целиком — но только
если рендер действительно отличается от того, что лежит на диске (иначе
no-op). Если формулы ещё нет, эта команда её создаёт; tap не публикуется и
remote не изменяется. Для read-only проверки byte-identity без создания
файла — сравнить отрендеренный шаблон с тем, что лежит на диске, ничего не
трогая:

```bash
./scripts/sync-homebrew-formula.sh --check
```

(`make check-homebrew-formula` — это другая проверка: она вызывает внешний
`verify-distribution.sh`, который сверяет только `url`/`version`/`tag`/
`revision` и отсутствие HEAD-источника, и не знает о byte-identity
рендеринга вовсе.)

`make homebrew-reinstall` сначала синхронизирует формулу, затем выполняет
`brew reinstall --build-from-source`, проверяет `brew list --versions
openrouter-devtap` и версию бинарника (по explicit path, см. ниже), и `brew
test`. Для первой установки вместо reinstall используйте:

```bash
make sync-homebrew-formula
brew install --formula --build-from-source "$(brew --repository)/Library/Taps/local/homebrew-tap/Formula/openrouter-devtap.rb"
```

Формула `openrouter-devtap` — `keg_only`: ничего из неё не линкуется в
`$(brew --prefix)/bin`. Поэтому она структурно не может столкнуться с
публичным каналом (`openrouter-model-tracker`/`omt`), даже если обе формулы
установлены одновременно — а не только по факту разных имён. Следствие:
бинарник не появляется на `PATH`, все проверки и ручные вызовы обращаются к
нему по explicit path:

```bash
"$(brew --prefix local/tap/openrouter-devtap)/bin/openrouter-devtap" --version
```

Этот workflow является distribution contract: после exact tag он проверяет tag и
immutable revision formula до любой reinstall. Stable install не использует
`--HEAD`, branch или hardcoded old version — у `keg_only`-формулы без
задекларированного HEAD-источника `--HEAD` тем более невалиден. Если
локального tap или formula нет, `make check-homebrew-formula` завершается
blocker вместо проверки случайного текущего checkout.

Формула: `$(brew --repository)/Library/Taps/local/homebrew-tap/Formula/openrouter-devtap.rb`.

**Legacy-latch.** Пока в том же каталоге `Formula/` существует старый файл
`openrouter.rb` (коллизионная форма: bare `openrouter` binary + alias `omt`,
ровно то, что рисковало столкнуться с реальным `/opt/homebrew/bin/omt`), и
`make sync-homebrew-formula`, и `./scripts/sync-homebrew-formula.sh --check`
завершаются `BLOCKED:` и ничего не делают — латч встроен в сам
`scripts/sync-homebrew-formula.sh` (в оба его режима, sync и `--check`), а
не в `make check-homebrew-formula`: та цель идёт через отдельный, не
связанный с этим latch'ем `verify-distribution.sh` и его вообще не
затрагивает. Это одноразовая миграция, которую нельзя случайно пропустить.
Remediation: убедитесь, что `openrouter` сейчас не установлен (`brew list
--versions openrouter`), затем в tap-checkout выполните `git rm
Formula/openrouter.rb && git commit`; после этого `make
sync-homebrew-formula` создаёт `openrouter-devtap.rb` как обычно.

При установке или переустановке через локальную disposable Homebrew formula
Bash completion генерируется и устанавливается автоматически:

```bash
brew install bash-completion@2
make sync-homebrew-formula
brew install --formula --build-from-source "$(brew --repository)/Library/Taps/local/homebrew-tap/Formula/openrouter-devtap.rb"
make homebrew-reinstall   # обновить бинарник и completion
```

Один раз убедитесь, что установленный `bash-completion@2` загружает каталог
completion Homebrew при старте Bash (см. [Bash completion](#bash-completion)
ниже — тот же startup script нужен для обоих сценариев). Последующая установка
или переустановка обновляет completion-файл, но не изменяет уже запущенную
shell-сессию автоматически.

После клонирования полезно выполнить `make install-hooks` — это включает
pre-commit проверку, которая блокирует коммит приватных ключей и credentials в
отслеживаемых файлах.

### Имена установки

Локальный installer имеет один canonical executable: `$(BINDIR)/openrouter`.
`$(BINDIR)/omt` всегда является управляемым symlink на этот canonical путь;
оба имени проходят одинаковые exact `--version`, `version` и `--help` проверки.
Замена binary и alias выполняется под одним lock после успешного preflight.

Migration contract для существующего `omt` консервативен: принимается symlink с
target `$(BINDIR)/openrouter` (или relative `openrouter`), а также только
исполняемый Homebrew-owned target вида `../Cellar/openrouter/<числовая-версия>/bin/omt`
(либо такой же абсолютный target внутри prefix, содержащего `BINDIR/bin`). Это
явный predicate для миграции старого Homebrew alias, а не принятие произвольных
symlink; regular file, directory, foreign symlink и dangling symlink считаются
unmanaged, install завершается ошибкой и сохраняет объект. `uninstall` удаляет
только managed symlink и canonical binary с валидным marker; mismatched или
unmanaged `omt` сохраняется. После миграции alias становится `omt -> openrouter`,
поэтому оба имени запускают один binary и проходят одинаковые exact checks.

## Onboarding record

| Поле | Значение |
| --- | --- |
| `project type` | Go CLI/TUI, read-only data refresh tool; публикуемый release-бинарник |
| `profiles` | `active`: plain CLI/TUI, build/release и supply-chain; `N/A`: daemon, container runtime |
| `OS/ARCH` | CI: `linux/amd64`; release-артефакты: `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64` (tar.gz) и `windows/amd64` (zip), кросс-сборка `CGO_ENABLED=0` с macOS-хоста; локальная distribution-проверка: macOS/Homebrew; runtime-верификация Windows не выполняется |
| `modes` | локальная работа без credentials; CI PR/push; exact-tag release с GitHub Release и static-key provenance |
| `channels` | active: GitHub Release binary/evidence; публичный Homebrew tap (`mikclegrok/tools`, правится вручную в отдельном репозитории); winget (`MikcleGrok.openrouter-model-tracker`, внешний модерируемый PR-канал в `microsoft/winget-pkgs`, см. «Winget submission»); Scoop bucket (`MikcleGrok/scoop-bucket`, собственный репозиторий, без внешней модерации, см. «Scoop bucket»); local-only: disposable Homebrew formula для разработки; `N/A`: container image |
| `version source` | release version только из clean checkout на exact `vMAJOR.MINOR.PATCH` tag; обычная сборка использует `git describe`; formula синхронизирует tag и revision |
| `Makefile targets` | baseline: `fmt-check`, `test-unit`, `test-acceptance`, `vet`, `security`, `dependency-check`, `secrets-check`, `sbom`, `check-docs`; release: `release-check`, `release-manifest`, `sign`, `attest`, `verify-provenance`, `checksums`, `verify-release` |
| `Docker toolchain image` | `N/A`: Docker toolchain не используется и не публикуется |
| `Docker runtime image` | `N/A`: контейнерный runtime не поставляется |
| `Docker runtime base image` | `N/A`: отсутствует shipped runtime image |
| `host-only exceptions` | `HOST-ONLY`: Homebrew reinstall/verification (`brew`, maintainer; macOS package-manager integration); CI Linux не утверждает этот канал |
| `owners` | maintainer: repository owner; release/security: maintainer |
| `SCA cadence` | weekly для publishable profile, а также каждый PR и перед каждым release |
| `SCA owner` | maintainer |
| `remediation deadline` | critical/high: 7 календарных дней; остальные findings: 30 календарных дней |
| `N/A controls/rationale` | Docker/container controls: `N/A`, контейнер не поставляется; published Homebrew tap verification: `N/A` в этом репозитории — публичный tap (`mikclegrok/tools`) правится вручную в отдельном репозитории, здесь нет ни CI, ни автоматической sync/verify для него (в отличие от local-only disposable formula, которую проверяет `make check-homebrew-formula`); winget publication verification: `N/A` за пределами pre-submission проверок — внешний модерируемый PR-канал (`microsoft/winget-pkgs`), merge и итоговая раздача решает внешний модератор, локально `make winget-submit-check` проверяет только совпадение digest/имени asset с `SHA256SUMS` и опубликованным GitHub Release до сабмита; Scoop bucket verification: verified — `hash`/`version`/`url` в сгенерированном манифесте сверяются с `SHA256SUMS` и опубликованным GitHub Release через `make scoop-submit-check` до любой записи в bucket-репозиторий; `N/A` — Windows runtime-верификация здесь так же отсутствует, как и для winget, а внешнего CI на bucket-репозитории тоже нет (в отличие от `winget-pkgs`, где смёрженный PR проходит собственную валидацию модератора); native macOS CI: `N/A`, release builder Linux, macOS покрывается локальным Homebrew gate |
| `last reviewed` | 2026-09-12 |
| `review trigger/profile state` | active; пересмотр при изменении release channel, version source, signing/provenance, trust boundary или не позднее 2026-11-08 |

## Команды

### Семантика score, quality и tier

`Benchmark score` — сырое наблюдение с явными `metric`, `value`, `unit`, `source`,
`measured variant` и датой проверки. SWE-bench Verified хранится в процентах;
LMArena хранится отдельно как сырой Elo. Arena Elo не сравнивается с процентом
SWE-bench и не подменяет его.

`Capability estimate` / Claude tier — ручная Claude-relative оценка из
`model-map.tsv`. Она не выводится из score, score не выводится из tier и не
является измеренным quality. `Quality` и `quality>=` означают только
rankable exact-product benchmark observation.

Перед публикацией score проходит source-family-aware structured identity gate.
Для SWE-bench/vals: если строка нашлась по ключу, сопоставленному в `model-map.tsv`
(`vals=`/`swebench=`), это сопоставление и есть утверждение об идентичности — по
умолчанию оно доверяется, даже если ключ текстово не совпадает со slug'ом
OpenRouter (разные пространства имён и написание на двух сайтах — обычное дело,
а не признак другого продукта). Для vals.ai доверие дополнительно перепроверяется:
строка сама эхом возвращает ключ, по которому её нашли (`measured variant`), и
несовпадение с сопоставленным ключом — это не разница в написании, а подделанная
или устаревшая строка, которая остаётся `variant_mismatch`. У swebench.com такого
поля для проверки нет (там `measured variant` — имя скаффолда сабмишена, а не эхо
ключа), поэтому его сопоставление доверяется напрямую, без встречной проверки.
Если сопоставленная строка на самом деле измеряет другой чекпоинт/вариант, а не
тот же продукт, — человек обязан явно пометить это маркером `!variant` на имени
источника в `model-map.tsv`, например `vals!variant=deepseek/deepseek-v4-flash-0731`:
deepseek/deepseek-v4-flash сопоставлена с vals.ai-ключом чекпоинта `0731`, а
каталожный canonical_slug модели содержит дату `20260423`, так что без маркера
это был бы тихий `exact_product` на самом деле другого чекпоинта. Помеченная
строка остаётся `variant_mismatch` и не ранжируется, несмотря на найденное
совпадение по ключу; ловит такое расхождение только человек, редактирующий файл —
код это не проверяет автоматически ни для vals, ни тем более для swebench.com.
Строка без сопоставления в `model-map.tsv` для этого источника по-прежнему
проверяется буквально против исходных идентификаторов OpenRouter
(slug/canonical_slug) — без каких-либо cross-namespace догадок.
Для Arena `modelKey` и configured `arena=` из `model-map.tsv` принадлежат отдельному
namespace и не сравниваются с OpenRouter slug/canonical_slug: exact возможен только
при непустом и совпадающем configured/source Arena key. Несовпадение доступного
provider, release/model variant, reasoning или configuration также блокирует score;
отсутствующая, неоднозначная или неполная Arena identity получает `missing_identity`
или `legacy_unknown` и не допускается в ranking. Cross-namespace догадок нигде нет
сами по себе — единственное место, где имя с одного сайта принимается за имя с
другого, это явное, курируемое человеком сопоставление `vals=`/`swebench=` в
`model-map.tsv`, описанное выше; Arena identity и любая несопоставленная строка
по-прежнему сверяются буквально. Старое snapshot без статуса получает
`legacy_unknown`; `exact_product` никогда не принимается только из входного status
и всегда пересчитывается.

Каждое наблюдение сохраняет raw value, metric, unit, source URL, measured
variant, checked date, identity status, uncertainty/error bar, sample size,
harness/scaffold, provider и configuration. Если источник поле не публикует,
сохраняется явное `н/д` при отображении и пустой/missing marker в snapshot, а
не молчаливое удаление provenance. Snapshot fallback помечается `stale` и
`[snapshot fallback]`, включая Arena metadata/source URL/license/model URL.

`notes.yaml` хранит ручное поле `copyright_guardrail` со значениями `enforces`,
`bypasses` и `unknown`. Оно описывает поведение модели при попытке обойти
ограничения на защищённый контент: соблюдение ограничений, готовность помогать
обходить их или отсутствие проверяемого результата соответственно. Пропущенное
значение считается `unknown`; лицензия модели для этого поля не используется.

В таблице `Score` показывает raw benchmark number и короткое состояние; Q/P
равен только `valid benchmark quality / mixed price`, а при mismatch, legacy,
missing или ручном observation-only значении равен `н/д` и сортируется последним.
`utility` — отдельная value heuristic: она может учитывать manual tier premium,
но не меняет quality и не делает invalid score rankable. Detail view показывает
metric, unit, source/provenance, measured variant, identity status и manual tier.

- `openrouter init [--config PATH] [--data-dir PATH]` — создать пользовательский конфиг и локальный каталог кэша; существующие пути не изменяются
- `openrouter refresh|update|up [--output PATH] [--dry-run] [--force]` — собрать данные и перезаписать документ. Обычный refresh сохраняет fallback из предыдущего snapshot. Каталог OpenRouter (список моделей, цены, контекст) каждый refresh берёт из сети, TTL HTTP-кэша действует только на источники оценок. `table`, `tui` и `report` сами выполняют refresh, если snapshot старше `cache.ttl` (по умолчанию 12h); при ошибке показывают старый snapshot с предупреждением. `--force` обходит TTL HTTP-кэша, выполняет сетевые GET и требует успешной обработки всех четырёх source jobs; при ошибке возвращает failed jobs и не публикует document, snapshot или price history. `--force --dry-run` также валидирует все источники и возвращает ошибку при их сбое, но не публикует durable model outputs; успешные raw HTTP cache body/metadata могут обновиться. Progress считает job обработанным после success или failure, а итоговый результат отдельно сообщает об ошибке.
- `openrouter check` — только отчёт, без записи; кроме ручной карты показывает
  изменения полного каталога OpenRouter с момента последнего успешного `refresh`
- `openrouter report [-s|--sort KEY] [--ranking=legacy|tier|mixed-utility] [--score-source=swebench|arena|general] [--output PATH] [--open] [--format=markdown|html|both] [--refresh]` —
  офлайн перегенерировать `docs/openrouter-model-comparison.md` (и, с
  `--format html`/`both`, HTML-версию рядом) из последнего локального снимка,
  без обращения к сети; при отсутствующем снимке выполняется тот же
  однократный сетевой bootstrap, что у `table`/`tui` (см. ниже). `--refresh` —
  единственное исключение из офлайн-поведения, строго опциональное: сначала
  выполняет тот же fetch/merge/publish-путь, что и `openrouter refresh`
  (та же функция, `runRefresh`, то же поведение ошибок и progress-вывод), и
  только затем рендерит отчёт из уже обновлённого снимка — эквивалент
  `openrouter refresh && openrouter report`, но одной командой. Без
  `--refresh` поведение `report` не меняется ни на байт: сеть не
  затрагивается. По умолчанию
  `--sort` равен `q/p`, `--ranking` — `mixed-utility`, `--score-source` —
  `swebench`, `--format` — `markdown`. `--sort`/`--ranking`/`--score-source`
  задают порядок и заголовок только новой секции «Рейтинг моделей по цене и
  качеству» — «Фавориты» и tier-таблицы по-прежнему ранжируются
  `model.RankFavorites`/`model.TierRows` независимо от `--sort`. `--format
  html`/`both` пишут второй, самостоятельный HTML-файл (инлайн CSS/JS, без
  внешних зависимостей и без новых Go-модулей) с ровно теми же секциями и
  колонками, что и Markdown, плюс кликабельная сортировка «Рейтинга» и
  таблицы бесплатных моделей и внутренние ссылки обзор → проверка → аудит;
  путь HTML по умолчанию получается заменой расширения у `--output`/
  `default_output` на `.html`, а под явным `--output` вместе с `--format
  html` путь используется буквально (`--format both` всегда выводит HTML
  заменой расширения — второго флага пути для HTML нет). `--format both`
  публикует Markdown и HTML одной атомарной транзакцией, так что они не
  могут разойтись на диске. `--open` открывает записанный документ (HTML,
  если он записан, иначе Markdown) системным обработчиком; если открыть не
  удалось — предупреждение в stderr, команда всё равно завершается успешно
  (файл уже записан). Не путать с `history --format report` ниже — тот
  формат относится к таблице истории цен, а не к этой команде. При
  нестандартных `pricing.mix_input_weight`/`mix_output_weight` в конфиге
  `report` (как и `table`/`tui`) показывает Q/P, пересчитанный с учётом этих
  весов, тогда как `refresh` использует встроенный блендинг 3:1 — на
  дефолтном конфиге числа совпадают, при нестандартном между `report` и
  `refresh` возможно небольшое расхождение Q/P в одном и том же документе.
- `openrouter history [--model SLUG] [--since RFC3339|YYYY-MM-DD] [--format markdown|tsv|report] [--no-pager]` — показать историю цен; по умолчанию `--format` равен `report`. `report` без `--model` агрегирует **все** отслеживаемые модели в одну выровненную по колонкам таблицу с колонкой `Slug`: дедуплицированные по цене ряды (один ряд на отдельную цену — диапазон дат и число дней вместо повторяющейся строки на каждое ежедневное наблюдение), в порядке slug, а внутри slug — хронологически; графиков нет — сотни графиков не вид, а таблица, которую прокручивает `less -S`. `report` с `--model` не изменился: та же дедуплицированная таблица для ОДНОЙ модели плюс подписанный столбчатый график по каждому из input/output рядов с осью $ и датами; ширина графика подстраивается под реальный терминал, если stdout — TTY, иначе использует `pricehistory.DefaultChartWidth`. `markdown`/`tsv` не изменились: полный журнал изменений по всем моделям (или по одной при `--model`), построчно, байт-в-байт как раньше — для скриптов и копирования в документацию. `--since` фильтрует наблюдения до дедупликации, поэтому `From` первого ряда — это первое оставшееся после фильтра наблюдение, а не истинное начало действия этой цены. Как и у `table`, в интерактивном TTY вывод передаётся в `less -S`, если не указан `--no-pager`, а при перенаправлении в pipe или файл pager не запускается — это верно для всех трёх форматов. `make history` в интерактивном терминале теперь тоже открывает `less`, как и `make table`.
- `openrouter tui [--filter FILTER]` — интерактивная таблица; `f` открывает редактор структурированного фильтра и применяет его сразу, а подтверждённый custom-фильтр сохраняется в `tui_filter` пользовательского `config.yaml` и загружается при следующем запуске. Если `tui_filter` отсутствует, пуст или равен legacy `has-q/p`, используется текущий `default_filter` (по умолчанию пустой — показываются все модели каталога), и его effective-поля показываются в редакторе. Качество и Q/P не применяются к default-каталогу без явного предиката. Явный `--filter` имеет приоритет над сохранённым и default-значением; `--filter=` намеренно отключает все фильтры. Очистка фильтра в редакторе удаляет persisted override, поэтому после reload снова применяется default. Изменение `default_filter` в конфиге подхватывается следующим auto-refresh TUI.
- В TUI источник оценки переключается прямо на основном экране клавишей `Space`; альтернативно нажмите `o`, стрелкой `Down` перейдите на `Score source`, затем нажмите `Space`. Это переключает `SWE-bench` и `Arena`. На основном списке `Enter` открывает подробную страницу модели. Текущий источник виден в meta-строке, Settings и status hints.
- Строка свежести TUI различает происхождение времени: `net` — время последнего сетевого получения каталога OpenRouter из `Snapshot.Freshness`, `bench` — дата `Checked` активного benchmark source (`mixed`, если даты различаются), `price obs` — дата последнего локального `price-history` observation. Публикационные поля `model-snapshot.json.updated_at` и `fetched_at` не являются свежестью внешних данных и в TUI не показываются как таковая. Отсутствующие значения отображаются как `unknown`; `*` означает stale/fallback для benchmark или price.
- Клавиши TUI можно переопределить в том же YAML-конфиге через `tui_keymap`. Контексты и действия проверяются отдельно, поэтому одинаковый `space` допустим в Settings, фильтре и выборе колонок. Binding может быть строкой или списком:

  ```yaml
  tui_keymap:
    main:
      open_settings: o
      open_details: [enter, right]
      language_toggle: [l]
      help: ['?']
      full_help: f1
      navigate_up: [up, k]
      navigate_down: [down, j]
      switch_source: space
      cycle_availability: [p]
      toggle_layout: [v]
    settings:
      close: [esc, o]
      navigate_up: [up, k]
      navigate_down: [down, j]
      switch_source: [space, enter]
    detail:
      close: [esc, left, h]
      navigate_up: [up, k]
      navigate_down: [down, j]
  ```

  Доступны также контексты `help`, `columns` и `filter` с действиями `close`, `full_help`, `navigate_up`, `navigate_down`, `toggle` и `apply` по смыслу контекста. Неизвестные действия/контексты, пустые bindings и повтор одного binding для разных действий в одном контексте дают ошибку конфига. При reload TUI эта секция перечитывается вместе с `default_filter`, `tui_filter` и `tui_steps`; до успешной загрузки snapshot источник оценки не меняется, а Settings показывает pending или ошибку.
- `openrouter table [-s|--sort KEY] [-S|--slug] [-R|--reverse] [-n|--limit N] [-f|--filter FILTER] [--task-fit=short|long] [--notes] [--no-pager] [--score-source=swebench|arena|general] [--ranking=legacy|tier|mixed-utility]` — показать локальные данные моделей в plain-text таблице без Markdown и сети. По умолчанию показывается короткая колонка `Task fit`; `--task-fit=long` выводит полные keywords, а `--notes` возвращает прежнюю колонку `Note`. `--notes` нельзя смешивать с `--task-fit`. `-n N` оставляет первые `N` моделей после сортировки; standalone `-N` является shorthand для `-n N` (`-1`, `-20`), а `-0` и `-n 0` означают отсутствие лимита. Фильтр можно повторять: внутри одного `task_fit:K1,K2,...` keywords объединяются через OR, повторные `task_fit:` predicates — через AND, а остальные фильтры объединяются через AND; пустой `task_fit:` выбирает модели без task fit.
- `openrouter completion bash` (`omt completion bash`) — сгенерировать Bash completion
- `openrouter version`
- `openrouter --version` — показать версию бинарника
- `openrouter feedback init` — клиентская часть provisioning для опционального `feedback-server`
  (см. «Feedback» ниже); ничего не делает с обычным каталогом данных/кэшем и не требует `--data-dir`.

Версия release-бинарника является нормализованным SemVer 2.0.0 без префикса `v`.
Единственный источник release-версии — чистый checkout на exact immutable tag
`vMAJOR.MINOR.PATCH` с optional prerelease (`-rc.1`); build metadata (`+...`) запрещена.
Обычная локальная сборка по-прежнему показывает descriptive version от `git describe`.

### Feedback (экспериментально, по умолчанию выключено)

`feedback-server` — отдельный процесс и отдельный бинарник (`cmd/feedback-server`), который хранит
личные и агрегированные community-оценки моделей в собственной SQLite-базе и отдаёт их по HTTP. Он
не заменяет и не трогает обычный каталог данных `openrouter-model-tracker`: TUI обращается к нему
только как HTTP-клиент, а при остановленном или недоступном сервере весь остальной функционал
(`table`, `tui`, `refresh`, `report`, `history`, ...) работает точно так же, как без этой фичи.
Секция `feedback:` в `config.yaml` по умолчанию отсутствует, `feedback.enabled` по умолчанию
`false` — старый конфиг без этой секции по-прежнему проходит загрузку без изменений, а неизвестные
поля конфига по-прежнему отклоняются.

`feedback-server` пока не входит ни в один из способов установки из раздела «Installation» в
README (brew/curl/scoop/winget ставят только `openrouter`/`omt`) — соберите его из исходников:

```bash
go build -o feedback-server ./cmd/feedback-server
```

Локальный запуск (single-user MVP: оба процесса — `feedback-server` и `omt`/`openrouter` — на одной
машине под одним доверенным OS-пользователем; секреты не передаются по сети и не появляются в
аргументах командной строки, конфиге или логах):

1. Создать секреты сервера. `feedback-server` требует ОБА token-файла для старта, даже если
   consumer-эндпоинт (доверенный `.../feedback/signal` для внешнего inference runtime, см.
   `internal/feedback/consumer`) пока не используется:

   ```bash
   feedback-server token init --token-file ~/.config/openrouter/feedback-token
   feedback-server consumer-token init --consumer-token-file ~/.config/openrouter/feedback-consumer-token
   ```

   Оба файла создаются атомарно с правами `0600` в каталоге `0700`; повторный `init` на уже
   существующий путь отказывает, а не перезаписывает secret. `consumer-token rotate` заменяет
   secret на новый, не трогая привязку `audience=assistant-runtime`/scope — после ротации нужно
   перезапустить `feedback-server` (и любой consumer).

2. Запустить сервер (по умолчанию слушает `127.0.0.1:8787`, база —
   `~/.local/share/openrouter-feedback/feedback.db`, бэкапы — `~/.local/share/openrouter-feedback/backups`):

   ```bash
   feedback-server \
     --token-file ~/.config/openrouter/feedback-token \
     --consumer-token-file ~/.config/openrouter/feedback-consumer-token
   ```

   Перед тем как принять первое соединение, сервер применяет миграции; ошибка миграции завершает
   процесс до открытия listener'а. `SIGINT`/`SIGTERM` останавливают сервер, дожидаясь завершения
   текущих запросов и закрывая базу.

3. На клиентской машине выполнить `openrouter feedback init` (или `omt feedback init`) — команда
   создаёт `feedback.identity_file`, если его ещё нет (иначе переиспользует существующий), и
   проверяет, что `feedback.token_file` читается. Сам shared secret она не генерирует и не
   копирует — это уже сделано шагом 1; `feedback init` только связывает клиента с уже созданным
   token-файлом и заводит локальный псевдоним-identity:

   ```bash
   omt feedback init --config ~/.config/openrouter/config.yaml
   ```

   Дефолтные `feedback.token_file`/`feedback.identity_file` — те же пути, что и созданный на шаге 1
   token-файл (`~/.config/openrouter/feedback-token`/`~/.config/openrouter/feedback-identity`), так
   что при обычном single-user MVP шаги 1 и 3 совпадают по пути без дополнительной настройки конфига.
   Относительные `token_file`/`identity_file` в `config.yaml` разрешаются относительно самого файла
   конфига, как и `data_dir`/`default_output`.

4. Включить фичу в `config.yaml`:

   ```yaml
   feedback:
     enabled: true
   ```

   `endpoint`/`token_file`/`identity_file`/`request_timeout` можно не указывать — используются те
   же дефолты, что и выше. После этого на карточке модели в TUI появляется рабочая вкладка Feedback:
   своя оценка, оценка сообщества, своя позиция и отзыв, с async-загрузкой и явными
   loading/offline/error состояниями.

Пока `feedback.enabled: false` (дефолт) или `feedback-server` не запущен/недоступен, вкладка
Feedback в TUI остаётся видимой, но показывает explanatory disabled/offline state — это осознанное
поведение (graceful degradation), а не ошибка. Отключение `feedback.enabled` или полная остановка
`feedback-server` никак не влияет на остальной `openrouter-model-tracker`.

#### «Мои оценки» / «My ratings» (хоткей `M`)

Хоткей `M` (заглавная — отдельно от строчной `m`, переключателя ranking mode) переключает
основной список моделей в отдельный вид «Мои оценки»/«My ratings»: только модели, которые
текущая identity уже оценила через вкладку Feedback, отсортированные по собственной оценке, а
не по quality/q-p, как в обычном ranking-режиме; повторное нажатие `M` возвращает к обычному
списку на ту же позицию курсора. Для каждой строки показываются её номер в этом персональном
списке, модель (с иконками, как в основном списке), собственная оценка (1–5) и `base_position` —
позиция модели в обычной (не персональной) таблице, если она в ней присутствует, иначе
«не ранжировано»/"not ranked yet". Пока текущая партия оценок ещё не загружена, показывается
статус загрузки; если часть запросов к `feedback-server` завершилась ошибкой, уже полученные
строки остаются видимыми, а статус отдельно сообщает, сколько оценок не удалось получить; если
ни одна модель ещё не оценена — поясняющее сообщение вместо пустой таблицы. Навигация
(`↑↓`/`j`/`k`, `Enter`/`→` для деталей) и универсальные хоткеи (`x`, `Esc`) работают в этом виде
так же, как в основном списке. Как и вкладка Feedback, вид «Мои оценки» требует включённого
`feedback.enabled: true` и доступного `feedback-server`; при отключённой фиче `M` показывает то
же disabled/offline-объяснение, что и сама вкладка Feedback, вместо открытия вида.

Доверенный consumer-эндпоинт (`.../feedback/signal`, `feedback-server consumer-token init|rotate`)
предназначен для будущей внешней интеграции с inference runtime и не используется ни `omt`/
`openrouter-model-tracker`, ни `feedback-server` сам по себе — текущий `cmd/openrouter` не является
inference runtime и не читает community signal.

#### Rollout доверенного consumer (shadow → allowlist)

Provisioning consumer credential (`feedback-server consumer-token init`, см. выше) сам по себе не
означает, что community signal уже разрешено использовать для routing/warning решений — включение
проходит двумя последовательными стадиями, а не одним flag'ом.

1. **Shadow/read-only.** Trusted consumer запрашивает `.../feedback/signal` через HTTP/reference
   adapter, но policy/routing рантайма при этом не меняется — ответ только наблюдается и логируется
   для сравнения: deterministic threshold/TTL поведение, доля typed adapter errors
   (`unavailable`/`unauthorized`/`incompatible_schema`/`policy_rejected`) и fallback rate. На этой
   стадии сигнал ничего не решает — только собирает данные для следующего шага.
2. Переходить к стадии 2 можно только после периода shadow-наблюдения и отдельного
   **contract/security sign-off** — не по таймеру и не по «метрики выглядят нормально».
3. **Allowlist / ограниченное влияние.** После sign-off сигналу разрешается влиять только на
   структурированные, allowlisted routing/warning решения, которые уже описывает policy contract
   (`internal/feedback/consumer/policy.go`, тип `PolicyDecision`) — никогда на сырые текстовые
   отзывы и никогда как unstructured prompt injection. Реальное подключение к генератору ответа —
   отдельный интеграционный проект вне рамок этого rollout; референсный
   `internal/feedback/consumer/fakeflow.go` доказывает только порядок `provider → policy →
   generator` и baseline fallback при ошибках, а не готовую интеграцию с рантаймом.
4. **Rollback.** Consumer rollout откатывается независимо от пользовательского feedback в любой
   момент: `feedback-server consumer-token rotate` (см. выше) немедленно делает прежний consumer
   credential недействительным, ничего не меняя в `--token-file`, которым пользуются PUT/GET
   собственной оценки, TUI и community aggregate — они продолжают работать как раньше.

### Bash completion

Для текущей shell-сессии:

```bash
source <(openrouter completion bash)
```

Для постоянной установки в macOS Homebrew:

```bash
brew install bash-completion@2
mkdir -p "$(brew --prefix)/etc/bash_completion.d"
openrouter completion bash > "$(brew --prefix)/etc/bash_completion.d/openrouter"
BREW_PREFIX="$(brew --prefix)"
printf '%s\n' 'if [ -r "$(brew --prefix)/etc/profile.d/bash_completion.sh" ]; then' '  source "$(brew --prefix)/etc/profile.d/bash_completion.sh"' 'fi' >> "$HOME/.bash_profile"
source "$BREW_PREFIX/etc/profile.d/bash_completion.sh"
```

На Apple Silicon `brew --prefix` обычно равен `/opt/homebrew`, поэтому startup script
находится в `/opt/homebrew/etc/profile.d/bash_completion.sh`. На Intel macOS и Linux этот
путь может отличаться; используйте значение, которое возвращает `brew --prefix`.
Перезапустите shell или перезагрузите конфигурацию `bash-completion`, чтобы файл был подключён.

Для постоянной установки на Linux от имени пользователя:

```bash
mkdir -p "$HOME/.local/share/bash-completion/completions"
openrouter completion bash > "$HOME/.local/share/bash-completion/completions/openrouter"
```

Каталог `~/.local/share/bash-completion/completions` должен загружаться вашей установкой
`bash-completion`. Универсальная альтернатива — добавить в `~/.bashrc` одну строку:

```bash
source <(openrouter completion bash)
```

Completion включает команды и flags, в том числе `tui`, `table`, `--task-fit`, `--sort` и `--filter`.

## Makefile

Основные локальные цели:

```bash
make help
make build
make install
make upgrade
make reinstall
make uninstall
make verify-install
make install-smoke
make test
make test-unit
make test-acceptance
make test-all
make vet
make fmt-check
make check
make history
make table
make init
make version
make check-version
make check-tag
make check-homebrew-formula
make openrouter-launchd-refresh-check
make openrouter-launchd-refresh-install
make openrouter-launchd-refresh-status
make openrouter-launchd-refresh-start
make openrouter-launchd-refresh-uninstall
make release-check VERSION=1.0.0
make release-local
make release-github-check
make release-github
make winget-manifest
make winget-submit-check
make winget-submit
make scoop-manifest
make scoop-submit-check
make scoop-submit
make verify-release
make whats-new
make security
make dependency-check
make secrets-check
make sbom
make checksums
make verify-provenance
make signature
make check-docs
make demo-gif
```

#### Локальный installer

`make install` — канонический local installer для бинарника `openrouter`.
Сначала `TARGET` (по умолчанию `./cmd/openrouter`) собирается во временный каталог с текущим
`VERSION`, затем источник проверяется через `--version`, `version` и `--help`,
копируется во временный файл в том же `BINDIR` и атомарно заменяет
`$(BINDIR)/openrouter`. Режим executable сохраняется. `PREFIX` и конечный `BINDIR`
должны быть непустыми абсолютными путями. `PREFIX` по умолчанию равен `/usr/local`;
если `BINDIR` не задан явно, он равен `$(PREFIX)/bin`. Явный абсолютный `BINDIR`
является самостоятельным target, не зависит от `PREFIX` и может быть вне него;
containment относительно `PREFIX` не заявляется. До любых записей выполняются
path/source/version/help/target checks. На каждый `BINDIR` берётся bounded lock с
timeout 60 секунд, поэтому concurrent install/upgrade/reinstall сериализуются.
Все компоненты destination проверяются на symlink traversal по canonical path. Явный
`VERSION` не является только меткой сборки: несовпадение фактического ответа
бинарника отклоняется. На exact tag грязный checkout с release VERSION
отклоняется, чтобы изменённый исходный код не выдавался за release.

Для постоянной установки от имени пользователя, например на Linux без root:

```bash
make install PREFIX="$HOME/.local" BINDIR="$HOME/.local/bin"
make upgrade PREFIX="$HOME/.local" VERSION=1.15.0
make reinstall PREFIX="$HOME/.local"
make uninstall PREFIX="$HOME/.local"
make install-smoke
```

`make upgrade` и `make reinstall` вызывают тот же путь установки. Установка также создаёт
`$(BINDIR)/openrouter.openrouter-owner` mode 600 с фиксированным identifier, точным destination
и версией. `make uninstall` удаляет binary и marker только при полной валидации marker;
немаркированный binary (включая Homebrew-managed файл) сохраняется с WARN и exit 0, а
невалидный или mismatched marker сохраняет оба объекта и завершается ошибкой. Каталог и другие файлы
не удаляются. `make verify-install` устанавливает и повторяет
проверку, а `make install-smoke` прогоняет install/upgrade/reinstall,
отклонение бинарника с неправильной версией, параметризацию пути и uninstall в
одноразовом временном PREFIX. Local install пишет только в installation target и безопасные
временные файлы, которые удаляются после завершения; checkout не получает `bin/openrouter`
от install-flow. Binary заменяется атомарно после preflight; marker обновляется отдельно под lock с rollback при ошибке, где это возможно. Installer не обещает all-at-once visibility пары binary/marker. Homebrew formula находится вне этого checkout и
остаётся отдельным distribution channel; local installer не вызывает `brew` и
не зависит от formula. Lock использует уникальный owner token/file и bounded wait 60 секунд;
cleanup проверяет owner token даже при ошибке его инициализации и не удаляет заменённый foreign lock. Это не устраняет фундаментальное shell TOCTOU
ограничение между проверкой и операцией.
Symlink rejection best-effort: lock снижает concurrent race, но shell TOCTOU не может
защитить от malicious concurrent replacement каталога.

Acceptance-тест версии использует `OPENROUTER_EXPECTED_VERSION`, который `make test` и
`make release-check` передают из `VERSION`; при прямом запуске `go test ./tests/...` используется
локальное dev-значение `0.0.0-dev`.

`test-unit` запускает быстрый набор тестов пакетов `internal/...` и `cmd/...` с
отключённым test cache. `test-acceptance` сначала собирает `bin/openrouter`, затем
запускает black-box проверки `tests/run/acceptance` через реальный process boundary.
Если нужно исключить stale binary и проверить CLI end-to-end, используйте полный gate
`make test-acceptance`, а не прямой запуск acceptance-тестов.
`test-all` объединяет оба набора. Сетевой `refresh` намеренно не входит в быстрый
CI-гейт: функциональные тесты источников используют `httptest`, а production-like
прогон требует отдельного контролируемого окружения.

Makefile является единственным публичным интерфейсом build/test/security/release
действий и не зависит от текущего каталога. `dependency-check` и `sbom` требуют
внешние scanners и завершаются ошибкой при их отсутствии; это не скрытые NO-OP.
Dependency evidence использует строгую схему v2: статусы `blocked`, `error`,
`partial` и `passed` не смешиваются, а запись содержит findings, policy decision,
digest входных файлов, metadata инструментов/базы и native outputs.
`verify-provenance` и `signature` по умолчанию используют `PROVENANCE_PROFILE=local`:
это явный `NOT APPLICABLE` с кодом 0 без вызова cosign и без signed/provenance
evidence. `candidate` сохраняет ту же семантику для pre-tag gate. Для отдельной
публикации можно явно выбрать `PROVENANCE_PROFILE=external` (алиас `published`);
оба профиля проходят одинаковый полный verification path, включая
`cmd/evidencecheck`, и завершаются fail-closed при отсутствии public key или
evidence. Read-only verification не требует `COSIGN_PRIVATE_KEY`; он нужен
только для `sign` и `attest`. Локальный flow не использует `codesign` identity
как cosign key и не создаёт secret `openrouter-model-tracker/cosign-key`.
Подробный scope находится в `docs/security.md`.

`openrouter table` и `make table` читают `model-map.tsv`, `notes.yaml` и последний локальный
снимок из `model-snapshot.json` (версионированный файл в корне каталога данных, рядом с
`model-map.tsv`). Сами они к сети не обращаются; если локального снимка ещё
нет, `table`/`tui`/`report` один раз выполняют bootstrap-`refresh` по сети
(`ensureLocalSnapshot`), а дальше работают уже полностью офлайн — отдельного
предварительного `openrouter refresh` для первого запуска не требуется. Этот
bootstrap завершается с ошибкой, только если нет ни снимка, ни доступного
`--output`/`default_output`, из которого его получить.

Проверка distribution metadata делегирована в `../guide-tools/bin/guide-distribution-verify`
через `scripts/verify-distribution.sh`; путь можно переопределить через `GUIDE_TOOLS_ROOT`.

По умолчанию таблица сортируется в явном режиме `utility` с ranking `mixed-utility`: сначала идут rankable-модели, а платные модели сравниваются по безопасной YAML expression formula. Без `formula` действует value heuristic формула `score + price_weight*tier_factor*ln(1+quality_price)`, где `price_weight=10`, price mix равен 3:1, а факторы `opus=1`, `sonnet=1`, `haiku=0.5`, `free=0`. Она не меняет quality и не делает invalid observation rankable. Бесплатные rankable-модели сравниваются по score. `--sort` принимает `utility`, `name`, `slug`,
 `context`, `input`, `output`, `price`, `quality`, `q/p` и `utility`, а также `Q`, `P`, `QP`; явный `q/p` всегда сортирует по показанному raw Q/P независимо от `--ranking`, а `utility` использует выбранный ranking. `Q` означает valid quality по убыванию, `P` — price по возрастанию, `QP` — q/p по убыванию. Фильтры: `paid`, `free`, `scored`, `tier:VALUE[,VALUE...]`, `task_fit:K1,K2,...`, `task_fit:`, `quality>=N`, `context>=N`, `input<=N`, `output<=N`. `tier:VALUE[,VALUE...]` — точный фильтр по одному или нескольким tiers: например, `tier:opus,haiku` выбирает Opus или Haiku; `tier:sonnet` выбирает только Sonnet. `(any)` означает отсутствие tier-предиката. Значение `free` остаётся допустимым в CLI-синтаксисе и выбирает только бесплатные модели. Внутри одного `task_fit:` keywords объединяются через OR, повторные `task_fit:` predicates — через AND, а остальные фильтры объединяются с результатом task-fit через AND: например, `openrouter table --filter 'paid,task_fit:implement,debug' --filter 'tier:sonnet'`. Операторы: `:` для выбора значения, `>=` для минимального порога и `<=` для максимального. `quality` использует только valid exact-product observation активного источника и шкалу `0..100`; mismatch, legacy и observation-only исключаются. Для удобства допускается дробный формат `0..1`, поэтому `quality>=0.8` эквивалентно `quality>=80`. Качество и Q/P сортируются по убыванию, `--reverse`/`-R` инвертирует основной порядок, а отсутствующие или неранжируемые значения всегда остаются в конце. Затем применяется `--limit`, поэтому `-n 1` выбирает первую модель уже отсортированного результата. `--reverse` меняет основной порядок, slug
остаётся детерминированным tie-breaker. В интерактивном TTY вывод передаётся в `less -S`, если
не указан `--no-pager`. При перенаправлении в pipe или файл pager не запускается.
Колонка `Task fit` рассчитывается по полной display width самого длинного значения и не
обрезается; если таблица шире терминала, `less -S` позволяет прокручивать её по горизонтали,
а pipe или файл сохраняют полный текст.
Для рейтинга моделей можно явно выбрать `--ranking=legacy`, `--ranking=tier` или `--ranking=mixed`.
`legacy` сохраняет прежнюю сортировку по Q/P и включается только явно. `tier` использует
лексикографический ключ `rankable, tier, score, Q/P, price`: Opus существенно выше Sonnet/Haiku,
а цена учитывается только после качества внутри тира. `mixed` использует глобальную tier-adjusted utility
`score + price_weight*tierPriceFactor*ln(1+Q/P)`; `price_weight` берётся из `ranking.mixed_utility.price_weight` и по умолчанию равен `10`:
абсолютное качество остаётся главным, но цена заметно влияет на близкие результаты. `task_fit`
не участвует в формуле и не является multiplier. Без `--ranking` используется `mixed-utility`.
В TUI `m` переключает `tier-priority` и `mixed-utility`, а
текущий режим показывается в верхней meta-строке.

Источник оценки выбирается отдельно от режима ранжирования:
`--score-source=swebench` (по умолчанию) — SWE-bench Verified в процентах,
`--score-source=arena` — рейтинг Elo текстовой арены (`text_style_control`, overall) из официального
датасета Arena [`lmarena-ai/leaderboard-dataset`](https://huggingface.co/datasets/lmarena-ai/leaderboard-dataset) (CC BY 4.0),
`--score-source=general` — GPQA Diamond в процентах с `vals.ai/benchmarks/gpqa`.
Это три полностью
независимых представления: в режиме `arena` модель без Arena-строки показывает `н/д`,
даже если у неё есть настоящий SWE-bench-счёт, и наоборот. Значения `auto` нет — числа
трёх источников никогда не смешиваются в одной колонке; у пары swebench/general это
правило особенно важно, потому что обе шкалы — проценты, и подмена ничем не выдала бы
себя в самой цифре (заголовок колонки именно поэтому всегда называет эксперимент:
`SWE %`, `Arena Elo`, `GPQA %`). GPQA уже измеряется в 0–100, поэтому идёт в формулу
ранжирования и в колонку Q/P как есть, без нормализации, — и Q/P этого представления,
в отличие от Arena-based, стабилен между прогонами. Elo показывается сырым
(`1453 Elo`), а после min-max нормализации в 0–100 по текущему набору Arena-моделей
попадает и в формулу ранжирования, и в показанную колонку «Качество/цена» (так что
`price_weight` и tier-факторы остаются теми же) — у модели с минимальным Elo в наборе
Q/P может оказаться ровно `0.0`, независимо от её цены. Диапазон
нормализации зависит от текущего набора моделей, поэтому, в отличие от Q/P на основе
SWE-bench, Arena-based Q/P не стабилен между прогонами. Генерируемый
`docs/openrouter-model-comparison.md` по умолчанию собирается в семантике
`swebench` — так его всегда пишет `refresh`, у которого нет флага выбора
источника. `openrouter report --score-source=arena|general` перегенерирует
тот же документ офлайн в одном из двух других представлений; следующий
scheduled `refresh` вернёт файл к `swebench`-виду.

### Семантика Q/P и utility

Показанный Q/P и `sort:q/p` используют только canonical raw metric:
`raw_qp = valid_benchmark_quality / mixed_price`. Tier не входит в quality и не
может создать Q/P для mismatch, legacy, observation-only, missing или free
модели: такие строки получают `н/д` и остаются последними. `sort:utility`
отдельно может использовать `score + price_weight*tier_factor*ln(1+raw_qp)` как
value heuristic; это не quality и не benchmark score. Для `source=arena` quality
внутри Arena view строится из normalized Arena Elo, тогда как raw Elo остаётся
отдельно подписанным `Elo`.

### Настройка mixed utility

Иконки производителей CLI и TUI настраиваются в пользовательском YAML без пересборки:

```yaml
icons:
  manufacturers:
    openai: '🌀'
    anthropic: '🔶'
    google: '🌐'
    meta: '🔵'
    deepseek: '🐋'
    qwen: '🌸'
    mistral: '💨'
    xai: '🚀'
    xiaomi: '🟠'
    nvidia: '🟢'
    z.ai: '🔷'
    minimax: '🎲'
    moonshot: '🌙'
    tencent: '🐧'
  unknown: '❔'
```

Иконка должна быть одним символом из диапазона `U+1F300` и выше, без селектора
вариантов (`U+FE0F`). Ниже этого диапазона emoji-представление не является
свойством кодовой точки: терминал, у которого нет глифа в моноширинном шрифте,
подставляет emoji-шрифт и рисует два знакоместа там, где любая таблица ширин
сообщает одно, — так вели себя прежние `Ⓩ`/`Ⓝ`/`ⓧ`. Для `Ⓜ️` (meta), `♟️`
(minimax), `🌪️` (mistral) несовпадение работает в противоположную сторону:
библиотеки ширин утверждали 2 знакоместа, но реальный терминал рисует их только
на 1 знакоместо, что также разъезжает колонку.

Ширина первой колонки `Name` настраивается в той же секции `table` и применяется
к CLI и TUI:

```yaml
table:
  name_width: 40
  icon_gap: 1
  icon_gaps: {meta: 0, mistral: 3}
```

По умолчанию используется 40 display columns. Значения от 1 до 120 принимаются;
нулевые, отрицательные, слишком большие и некорректные значения безопасно
возвращаются к default. В TUI фактическая ширина дополнительно ограничивается
текущим viewport, поэтому узкие терминалы не переполняются.

`table.icon_gap` задаёт отступ после фиксированного слота иконки производителя
до его имени и применяется одинаково в CLI и TUI. Ширина слота по умолчанию
составляет 2 display columns, поэтому узкие glyphs получают padding внутри
слота, а сам glyph не изменяется. По умолчанию это 1 пробел; принимаются
значения от 0 до 8. Некорректные, отрицательные и слишком большие значения
возвращаются к 1. Между именем производителя и названием модели всегда остаётся
один пробел.

Ключи производителей нормализуются так же, как входное имя: обрезаются, пробелы
схлопываются, регистр игнорируется, а совпадение остаётся substring-поиском.
`table.icon_gaps` переопределяет gap только после фиксированного слота
(`icon slot -> manufacturer`);
граница `manufacturer -> model`, padding ячейки и `table.name_width` не меняются.
По умолчанию все производители, включая Meta и Mistral, используют глобальный
`icon_gap` (1). Значения override также ограничены диапазоном 0..8;
некорректный override возвращается к эффективному глобальному gap, поэтому его
можно переопределить обратно в 1 или задать любое другое значение.
Arena organization используется только при verified Arena identity; иначе сохраняется
fallback на Owner и Provider. Пустые или содержащие управляющие символы icons
игнорируются: для известного производителя используется его default, для unknown
используется `❔`. Изменение секции применяется при следующем запуске CLI/TUI.

Фильтр по умолчанию пустой: показываются все модели OpenRouter всех output-модальностей (`/api/v1/models?output_modalities=all`), включая бесплатные и без записи в `model-map.tsv`. Значение `default_filter: availability:paid`, которое раньше записывал `init`, считается таким же пустым; чтобы видеть только платные, задайте `paid`. Модель с нулевой ценой токенов, которая тарифицируется не за токены (за картинку, запрос, секунду видео), не считается бесплатной. Качество и Q/P — только явные predicates; дополнительно поддерживаются `has-q/p` и `availability:any|free|paid`.

Default filter для TUI настраивается отдельно и читается при запуске и auto-refresh:

```yaml
default_filter: ''
```

Шаги числовых полей редактора фильтра настраиваются без пересборки бинарника:

```yaml
tui_steps:
  quality_points: 5 # percentage points
  context_tokens: 8192 # integer tokens per step
  input_cents: 5 # cents per $/M per step ($0.05 by default)
  output_cents: 5 # cents per $/M per step ($0.05 by default)
```

Все значения должны быть неотрицательными целыми; отсутствующие или нулевые ключи
получают defaults `5/8192/5/5` (Input/Output по `$0.05`). `Context minimum` показывается целым числом
токенов, а Input/Output всегда показываются и сохраняются канонически с двумя
знаками после запятой. Шаг цены всегда равен настроенному числу cents, поэтому
переходы `$0.99 -> $1.00` и `$9.99 -> $10.00` не пропускаются.

Старые ключи `quality`, `context`, `input`, `output` остаются принимаемыми только
если в `tui_steps` нет новых ключей; они сохраняют прежнюю процентную семантику.
Смешивание старых и новых ключей отклоняется с ошибкой. Новый init-шаблон старые
ключи не создаёт. Конфиг перечитывается при каждом auto-refresh TUI
вместе с `default_filter`, поэтому изменение `tui_steps` применяется без перезапуска.

`tui_filter` имеет приоритет над `default_filter`, если это непустой custom-фильтр. Пустой `tui_filter` и legacy-значение `has-q/p` мигрируют на текущий `default_filter`; произвольные custom-значения не перезаписываются. CLI `--filter` имеет наивысший приоритет, включая намеренно пустой `--filter=`. Effective default показывается в форме своими полями, а не как `(any)`; очистка формы удаляет persisted override. Остальные hardcoded значения интерфейса и фильтрации (например, хоткеи, набор колонок, разрешённые имена predicates, ограничения ranking expression и semantic thresholds) не выносились.

Операционные defaults можно менять в конфиге без пересборки. Относительный `cache.dir` разрешается относительно `data_dir`; CLI flags имеют приоритет над config:

```yaml
cache:
  dir: cache
  ttl: 12h
  request_timeout: 30s
table:
  sort: q/p
  ranking: mixed
  score_source: swebench
  limit: 0
  task_fit: short
tui:
  refresh_interval: 5m
  sort: q/p
  ranking: mixed
  score_source: swebench
  limit: 0
```

`cache.ttl`, `cache.request_timeout` и `tui.refresh_interval` используют формат Go duration (`30s`, `12h`, `0s`). `tui.refresh_interval` читается при запуске; уже работающий TUI, как и раньше, перечитывает на auto-refresh только `default_filter` и `tui_steps`. Нулевой `limit` означает отсутствие ограничения. Невалидные duration и отрицательные limits отклоняются при загрузке конфигурации.

```yaml
ranking:
  mixed_utility:
    price_weight: 10
    price: {input_weight: 3, output_weight: 1}
    tier_factors: {opus: 1, sonnet: 1, haiku: 0.5, free: 0, default: 0}
    formula:
      op: add
      args:
        - var: score
        - op: mul
          args:
            - var: tier_factor
            - op: log1p
              args: [{var: quality_price}]
```

`formula` и `price_weight` нельзя указывать одновременно: конфигурация завершается ясной ошибкой вместо выбора одной из неоднозначных семантик. Разрешены vars `score`, `input_price`, `output_price`, `price_mix`, `quality_price`, `tier_value`, `tier_factor` и операции `add`, `sub`, `mul`, `div`, `neg`, `log`, `log1p`, `min`, `max`, `clamp`. Arity строгая, глубина максимум 16, узлов максимум 64. Все числа finite, price weights неотрицательны и имеют положительную сумму. Неизвестные ключи/vars/ops, деление на ноль и ошибки домена `log`/`log1p` отклоняются.

`ranking.mixed_utility.price` влияет только на внутренние переменные `price_mix`/`quality_price` формулы ранжирования. Показанная колонка Q/P и сортировка `price`/`q/p` берут блендированную цену из отдельного, независимого ключа:

```yaml
pricing:
  mix_input_weight: 3
  mix_output_weight: 1
```

По умолчанию `3`/`1` — тот же блендинг, что `MixedPrice` использовал всегда (`(3×input + output) / 4`), поэтому конфиг без этой секции ничего не меняет. Оба веса должны быть конечными, неотрицательными числами с положительной суммой — как и `ranking.mixed_utility.price`, невалидные значения (например `0`/`0` или отрицательное) отклоняются при загрузке конфигурации с ясной ошибкой.
Колонка `Claude` использует ручной `tier` из `model-map.tsv` как источник соответствующей ссылки.
Для `opus` выводится `>≈ Opus 5`, для `sonnet` — `≈ Sonnet 5`; для `haiku` и `free`
с rankable Score применяются пороги 70 и 60 относительно `Claude Haiku 4.5`, а без score используются
fallback `≈ Haiku 4.5` для `haiku` и `<≈ Haiku 4.5` для `free`. Неизвестный tier
отображается как `n/a`.
`Claude` и `Task fit` всегда выводятся полными значениями и могут сделать таблицу шире даже при
`COLUMNS=40`; в интерактивном режиме `less -S` позволяет прокручивать её горизонтально, а pipe
или файл сохраняют полный текст. Compact fallback относится только к структурным колонкам
(`Name`/`Slug`, `Status`, `Q/P`, `Context` и ценам), а также к выбранной последней колонке (`Task fit` или `Note`), но не к `Claude`.
При обычной ширине терминала первая колонка имеет минимум 30 и максимум 40 display columns, а
`Q/P` — максимум 5 display columns; числовые значения сохраняются, длинные fallback labels
обрезаются по display width;
для узких терминалов для этих структурных колонок используется compact fallback. В pager mode
она не сохраняется сверх максимума; `less -S` по-прежнему позволяет горизонтально прокручивать
остальные колонки.

`make refresh` явно изменяет данные checkout: обновляет `cache/`, версионированный
`model-snapshot.json` и генерируемый `docs/openrouter-model-comparison.md`. Для проверки
гонок используется `make race`.

LaunchAgent управляется через Make без необходимости запоминать путь к скрипту:
`make openrouter-launchd-refresh-install`, `make openrouter-launchd-refresh-uninstall`,
`make openrouter-launchd-refresh-status` и `make openrouter-launchd-refresh-start`. Эти цели передают
операцию в `scripts/launchd-refresh.sh`; `openrouter-launchd-refresh-check` использует только
dry-run и не вызывает `launchctl`. Все `OPENROUTER_*` переменные можно задать перед
Make-командой, например:

```bash
OPENROUTER_CONFIG="$HOME/.config/openrouter/config.yaml" \
OPENROUTER_DATA_DIR="$HOME/.local/share/openrouter" \
make openrouter-launchd-refresh-install
```

`make release-local` (алиас `make local-release`) включает в каждый `tar.gz`-archive
(macOS/Linux) бинарник и runtime-скрипты `scripts/launchd-refresh.sh` и
`scripts/cron-refresh.sh` с mode `0755`. Windows-`zip` содержит только `.exe`: эти
скрипты — bash-автоматизация для cron/launchd и на Windows неприменимы.
`scripts/launchd-refresh_test.sh` остаётся только в исходном checkout и
намеренно не входит в runtime package. Local-release проверяет наличие обоих скриптов,
отсутствие тестового скрипта и executable mode до вычисления checksum. GitHub Release
публикует те же archives вместе с binary/provenance artifacts. LaunchAgent использует
`cron-refresh.sh` как единственную refresh-логику, поэтому отдельного дублирующего
расписания в package не создаётся. Для Windows-архива проверяется, что он содержит
ровно одну запись, и имя этой записи — стабильное `openrouter.exe`, не зависящее от
версии (имя архива при этом остаётся версионированным,
`openrouter-<version>-windows-amd64.zip`). Это несущее условие для winget: winget
валидирует `RelativeFilePath` буквально против содержимого архива, а update-логика
`wingetcreate` матчит nested installer файлы по имени файла — версионированное
внутреннее имя означало бы, что апдейт манифеста на каждый релиз матчит пустое
множество, то есть сломанный манифест. См. «Winget submission» ниже.

`make release-check VERSION=1.0.0` — непубликующий pre-tag gate: проверяет чистоту
checkout, формат release-версии, локальный commit SHA, diff hygiene, форматирование,
тесты, vet, security baseline, secret scan и Unreleased notes; candidate binary
собирается только для локальной version-проверки. Этот target не создаёт checksum,
manifest или published evidence. Exact tag для него не требуется; planned tag является
только metadata.
После создания exact tag сначала выполните `make sync-homebrew-formula` в локальном
tap. Затем `make release-build` требует чистый checkout ровно на
`vMAJOR.MINOR.PATCH` (с optional prerelease) и падает, если формула содержит другой
tag или revision. Локальная проверка strict evidence
и собранного бинарника выполняется отдельным `make verify-local-artifact`;
`make verify-release` read-only проверяет локальный stable Homebrew channel: exact
tag/version/commit, clean checkout и formula, установленную версию, оба CLI version
вывода и `brew test`. `file://` formula не является доказательством GitHub publication,
подписи или provenance; эти проверки остаются внешними.
Ни один из этих target не создаёт tag,
не публикует, не устанавливает пакет и не меняет remote.

### Offline local release

`make release-local` (алиас `make local-release`) — канонический offline-flow для
уже созданного release tag. Сначала он требует clean checkout ровно на exact
`vMAJOR.MINOR.PATCH` tag через `check-tag`, затем запускает существующие
форматирование, тесты, vet, security, secrets и documentation checks. После этого
собираются deterministic `CGO_ENABLED=0` Go-бинарники для
`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64` и `windows/amd64`;
список можно переопределить через `LOCAL_RELEASE_PLATFORMS`. Windows-бинарник
собирается с суффиксом `.exe` и упаковывается в `zip` (требуются `zip` и
`unzip`; их отсутствие блокирует запуск до сборки), остальные — в `tar.gz`.

Результат сохраняется в persistent каталоге
`dist/local-release/<version>/`: архивы `tar.gz` и `zip`, `SHA256SUMS`,
`RELEASE_NOTES.md` и `manifest.json` с version, tag, commit, artifact, sha256 и
UTC `built_at`. Каталог локальный и игнорируется Git. Команда не создаёт и не
двигает tags, не меняет remote, не вызывает GitHub/GitLab, `gh`, API, Homebrew,
signing keys или secrets. Homebrew остаётся отдельным disposable local flow
через `sync-homebrew-formula` и `homebrew-reinstall`.

Для проверки на существующем теге:

```bash
make release-local
```

Если checkout dirty, detached от exact tag или в CHANGELOG отсутствует exact
version section с notes, команда завершается blocker до сборки артефактов.
Bootstrap-сценарий для macOS при запуске из корня checkout вызывается так:

```bash
./scripts/init.sh
make init
```

Из произвольного текущего каталога вызовите `<repo>/scripts/init.sh` или укажите
абсолютный путь к сценарию.

Сценарий определяет root checkout по своему расположению, собирает актуальный
`bin/openrouter`, затем вызывает безопасный `openrouter init` и `openrouter refresh`.
`init` только создаёт отсутствующие config/cache и не обращается к сети. `refresh`,
напротив, обращается к сети, обновляет кэш и domain data, а затем открывает готовый
отчёт через macOS `open`.

Пути можно переопределить переменными окружения:

```bash
OPENROUTER_CONFIG="$HOME/.config/openrouter/config.yaml" \
OPENROUTER_DATA_DIR="/path/to/project-data" \
OPENROUTER_OUTPUT="/path/to/report.md" \
<repo>/scripts/init.sh
```

`OPENROUTER_CONFIG` по умолчанию равен `~/.config/openrouter/config.yaml`,
`OPENROUTER_DATA_DIR` — root checkout, а `OPENROUTER_OUTPUT` —
`<root>/docs/openrouter-model-comparison.md`. Для CI/headless-режима отключите
открытие отчёта: `OPENROUTER_OPEN=0 ./scripts/init.sh`. Другим значением
`OPENROUTER_OPEN` можно заменить команду macOS `open`.

`make clean` удаляет только `bin/openrouter`; кэш и пользовательские данные не удаляются.

Конфиг по умолчанию — `~/.config/openrouter/config.yaml` (`data_dir`, `default_output`).

Инициализация из checkout создаёт только отсутствующие пути:

```bash
openrouter init
```

Настройки layout TUI сохраняются в `tui.layout` и `tui.top_n` (`all`, `top-paid-free`; default `top_n: 3`). В `top-paid-free` сначала выполняются фильтрация и сортировка, затем выбирается до `top_n` платных и бесплатных строк, substring search работает внутри этого результата, а глобальный `tui.limit` ограничивает объединённый список. Явные `availability:any|free|paid` и legacy-предикаты `free`/`paid` ограничивают соответствующие секции; `has-q/p` применяется к обеим секциям и исключает бесплатные строки без Q/P. `default_filter` и `tui_filter` соблюдаются буквально. `p` переключает availability, `v` переключает layout.

Будут созданы `~/.config/openrouter/config.yaml` и `<data_dir>/cache/`, если их ещё нет.
Шаблон конфига не содержит machine-specific абсолютных путей. Относительные
пути из config разрешаются относительно самого config-файла, поэтому запуск из
другого cwd не меняет runtime scope:

```yaml
data_dir: .
default_output: docs/openrouter-model-comparison.md
```

`model-map.tsv`, `notes.yaml` и `ignore-candidates.txt` остаются входными файлами checkout и
не создаются командой `init`. Повторный запуск сообщает `Already exists` и не перезаписывает
конфиг. Команда не обращается к сети и не создаёт snapshot, price history, HTTP cache или
сгенерированный документ.

Локальная descriptive версия берётся из `git describe --tags --always --dirty`, нормализуется
удалением только tag-префикса `v` и передаётся в Go через `-X main.version`. Поэтому checkout
на точном теге показывает SemVer без `v`, а commit после тега — descriptive suffix; изменённый
checkout дополнительно получает `-dirty`.

```bash
make release-build
```

Например, при checkout на теге `v0.1.0` ожидаемый вывод:

```text
$ ./bin/openrouter --help
Version: 0.1.0

openrouter collects prices and context from the public OpenRouter API, and scores from swebench.com,
vals.ai and the Arena leaderboard dataset using the manual model-map.tsv mapping, then regenerates the markdown document.

$ ./bin/openrouter --version
openrouter version 0.1.0
```

В обычной локальной сборке root help показывает текущее значение `git describe`, включая
suffix для commit после тега или `-dirty` для изменённого checkout.

`make whats-new VERSION=1.0.0` печатает только exact section `## [1.0.0]` из
`CHANGELOG.md` и завершается ошибкой, если такой section отсутствует. `release-check`
отдельно использует `## [Unreleased]` как pre-tag candidate notes.

Локальная Homebrew formula находится вне этого репозитория. `make sync-homebrew-formula`
вычисляет tag и immutable revision из checkout, а во время сборки формула вычисляет ту же
версию через `git describe` из checkout в `buildpath`, поэтому Homebrew больше не подставляет
свой `HEAD-<sha>` в Go ldflags. Exact tag показывает чистую версию, а commit после тега —
describe suffix.

### Winget submission

Публичное распространение через winget возможно только одним способом — PR в
`microsoft/winget-pkgs` (community-репозиторий, ревью модератора плюс ~30-40
минут автоматической валидации). Как и Homebrew tap, этот процесс полностью
локальный: никакого CI, `gh`-driven скрипт по аналогии с
`sync-homebrew-formula.sh`, никаких новых секретов (обычный интерактивный `gh
auth` с `public_repo`, cosign-ключ не участвует).

**Строгий порядок: только после `make release-github`.** `winget-submit-check`
проверяет, что GitHub Release с этим тегом уже опубликован и его asset
совпадает по имени (и, если API его отдаёт, по digest) с `SHA256SUMS` —
иначе winget-валидация скачает несуществующий release asset и упадёт. Этот
порядок закреплён механически (`BLOCKED:` + ненулевой exit), а не памяткой.

`PackageIdentifier` — `MikcleGrok.openrouter-model-tracker`
(`WINGET_PACKAGE_IDENTIFIER`), путь в winget-pkgs —
`manifests/m/MikcleGrok/openrouter-model-tracker/<version>/`. Сгенерированные
файлы (версия/installer/локаль, все три требуются winget-pkgs) лежат в
`dist/local-release/<version>/winget/` — этот каталог, как и весь `dist/`,
игнорируется Git и не коммитится.

Каждый релиз, после `make release-local && make release-github`:

```bash
make winget-manifest        # сгенерировать 3 YAML из local-release evidence
make winget-submit-check    # sanity: файлы совпадают с SHA256SUMS и опубликованным release asset
WINGET_DRY_RUN=1 make winget-submit   # превью команд gh, ничего не мутирует
make winget-submit          # sync форка → ветка → 3 файла через contents API → gh pr create
```

Разовый bootstrap (один раз на весь проект, до первого `winget-submit`):

```bash
gh repo fork microsoft/winget-pkgs --clone=false --remote=false
```

Первый PR (`New package: MikcleGrok.openrouter-model-tracker version <v>`)
проходит ревью первого паблишера и может занять дольше обычного и вызвать
вопросы про лицензию, описание или `Moniker`; последующие релизы — это `New
version: …` PR того же вида.

**Явные не-гарантии.** Смёрж и таймлайн публикации решают внешние модераторы
`winget-pkgs`, репозиторий на это не влияет. Никакой подписи `.exe`
(Authenticode/cosign) не добавляется — принятый риск, см.
[docs/security.md](security.md). Никакой Windows runtime-верификации в этом
репозитории не выполняется — то же ограничение, что и для остальных
Windows-артефактов (см. onboarding record выше).

### Scoop bucket

Третий Windows-канал — в отличие от winget, не в общем `ScoopInstaller/Extras`,
а в собственном репозитории: `scoop bucket add` принимает произвольный
git-репозиторий, без центрального индекса и без приёмки, поэтому канал можно
держать целиком у себя — ноль внешней модерации, полный контроль, та же
локальная `gh`-driven логика без CI, что и у winget и Homebrew tap.

**Строгий порядок: только после `make release-github`**, по той же причине,
что и у winget. `scoop-submit-check` проверяет, что GitHub Release с этим
тегом уже опубликован и его asset совпадает по имени (и, если API его отдаёт,
по digest) с `SHA256SUMS` — иначе `scoop install` получит 404 на
несуществующий release asset. Этот порядок закреплён механически (`BLOCKED:` +
ненулевой exit), а не памяткой.

Bucket-репозиторий — `MikcleGrok/scoop-bucket` (`SCOOP_BUCKET_REPOSITORY`),
путь манифеста — `bucket/openrouter-model-tracker.json` (`SCOOP_APP_ID`);
переменные `SCOOP_BUCKET_BRANCH`, `SCOOP_DIR` и `SCOOP_DRY_RUN` управляют
default branch bucket-репозитория, локальным каталогом вывода и режимом
превью соответственно. Сгенерированный манифест лежит в
`dist/local-release/<version>/scoop/bucket/openrouter-model-tracker.json` —
этот каталог, как и весь `dist/`, игнорируется Git и не коммитится.

Каждый релиз, после `make release-local && make release-github`:

```bash
make scoop-manifest         # сгенерировать JSON из local-release evidence
make scoop-submit-check     # sanity: hash/version/url против SHA256SUMS и опубликованного релиза
SCOOP_DRY_RUN=1 make scoop-submit   # превью gh-команд, ничего не мутирует
make scoop-submit           # GET (sha/404) → PUT в bucket/, либо no-op если уже актуально
```

`--submit` идемпотентен: `sha`, который возвращает GitHub contents API, — это
git blob SHA уже существующего файла; он сравнивается с `git hash-object`
локально сгенерированного манифеста, и при совпадении PUT пропускается без
единой мутации. Повторный `make scoop-submit` безопасен.

Разовый bootstrap (один раз на весь проект, до первого `scoop-submit`) —
создание нового публичного внешнего репозитория, полу-необратимое действие,
которое **требует явного «да» пользователя в момент исполнения**, а не
выполняется само по себе:

```bash
gh repo create MikcleGrok/scoop-bucket --public --description "Scoop bucket for MikcleGrok tools"
```

После создания нужно проверить фактический `default_branch` нового
репозитория и, если он не `main`, поправить `SCOOP_BUCKET_BRANCH`.

**Явные не-гарантии.** Никакой подписи `.exe` (Authenticode/cosign) не
добавляется — тот же принятый риск, что и для winget, см.
[docs/security.md](security.md). Никакой Windows runtime-верификации в этом
репозитории не выполняется — то же ограничение, что и для остальных
Windows-артефактов (см. onboarding record выше). Алиас `omt` в `bin`
манифеста — Scoop, в отличие от winget, поддерживает несколько шимов на один
`.exe`, поэтому на Windows он впервые появляется именно этим каналом — но
проверить его на реальной Windows-машине мы не можем: то же known-ограничение,
а не гарантия.

### Demo GIF

`docs/assets/tui-demo.gif` — два полных прохода одного и того же сценария:
Pass 1 на английском, затем сброс к исходному состоянию, переключение языка
(`l`) и Pass 2 — тот же сценарий на русском, без возврата обратно в EN. Обе
части структурно зеркальны и совпадают с комментариями `# 1.`–`# 5.` в
`docs/assets/tui-demo.tape` (блок `PASS 1: ENGLISH`) и их зеркальными копиями
в блоке `PASS 2: RUSSIAN`:

1. список моделей с фильтром `availability:paid`
2. два сорта (`q` — quality, `r` — q/p) по полному неотфильтрованному списку,
   со сбросом курсора на верхнюю строку перед каждым
3. структурный редактор фильтра (`f`, `quality>=80` и `input<=1`), сужающий
   тот же список, что оставил последний сорт
4. все 4 вкладки Detail (`1`-`4`: Identity, Pricing, Benchmarks, Fit & Notes)
5. все 6 секций Help (`?`, затем `1`-`6`: Overview, Score Sources, Hotkeys,
   Filters, Model Detail, Methodology)

Между проходами — блок `RESET` (`s`/`f`/`c`/Down 9/Right 3/Enter/`g`):
возвращает список к тому же состоянию, с которого начинался Pass 1 (423
модели, `availability:paid`, сорт `utility`), иначе Pass 2 сужал бы уже
суженный Pass 1 список вместо полного. Переключение языка (`l`) происходит
один раз, сразу после сброса, — `l` переводит весь интерфейс целиком (не
только Help), поэтому весь Pass 2 идёт на русском; обратного переключения в
EN нет, GIF заканчивается на последнем экране Pass 2.

Сценарий записи — `docs/assets/tui-demo.tape`.

Перегенерировать:

```bash
make demo-gif
```

Цель собирает `bin/openrouter` с реальной версией через существующую `build`
(тот же ldflags-механизм, никакой отдельной копии), затем прогоняет через
него `vhs`. Требуется установленный `vhs` (`brew install vhs`); без него цель
завершается `BLOCKED:` до сборки.

## Что правится руками

- `model-map.tsv` — какие slug'и отслеживаются, к какому тиру Claude отнесены и под
  каким **точным** именем модель известна каждому источнику. Никакого fuzzy-match:
  нет записи — нет оценки.
- `notes.yaml` — вся проза документа: примечания по моделям, обоснования фаворитов,
  таблица FLI, справочные цены Claude, оговорки, вручную заданные вендорские оценки и
  `task_fit` для рабочих задач. Поле `note` у модели — единственное двуязычное: либо
  обычная строка (устаревший формат, трактуется как русский текст с пустым переводом),
  либо `{ru, en}`, где `ru` остаётся каноническим текстом для документа и CLI, а `en` —
  перевод для TUI; пустая строка или отсутствующий ключ `en` значит «ещё не переведено».

`task_fit` — качественная taxonomy пригодности, а не score: `implement` (I), `plan` (P),
`research` (R), `debug` (D), `audit` (A), `refactor` (F), `test` (T). Порядок канонический,
дубликаты удаляются. Короткий вывод, например, `IT` или `IDFT` без плюсов; длинный — `implement + debug + refactor + test`.
Пустой список выводится как `n/a` и не означает плохое качество: это означает отсутствие
классификации.

`openrouter tui` открывает интерактивную локальную таблицу из последнего snapshot. Команда работает только в TTY и поддерживает те же сортировки (`name`, `slug`, `context`, `input`, `output`, `price`, `quality`, `q/p`, включая `q`, `p`, `qp`), `--sort`, `--reverse`, `--filter`, `--limit`, `--slug` и `--score-source`, что и `table`. Клавиша `/` выполняет отдельный substring search по Name/Slug, а `f` принимает structured-фильтры (`paid`, `free`, `scored`, `tier:VALUE[,VALUE...]`, `task_fit:K1,K2,...`, `task_fit:`, `quality>=N`, `context>=N`, `input<=N`, `output<=N`). Tier-фильтр использует точное OR-членство: `tier:opus,haiku` выбирает Opus или Haiku, а `tier:sonnet` — только Sonnet; `(any)` означает отсутствие tier-предиката. В пустом состоянии строка имеет значение `Tier: (any)` без чипа; после выбора конкретных значений видимыми чипами остаются только `opus`, `sonnet`, `haiku`; `free` остаётся совместимым с parser/backend, но не показывается как чип. Внутри одного `task_fit:` keywords объединяются через OR, повторные task-fit predicates — через AND, пустой `task_fit:` выбирает модели без task fit, остальные фильтры объединяются через AND; ошибочный structured-фильтр не меняет строки и показывается в status. Также поддерживаются выбор колонок (`c`), переключение Task fit/Note (`n`), ручное обновление (`R`) и справка (`?`). Все односимвольные хоткеи TUI работают и при русской раскладке клавиатуры: клавиша распознаётся по своей физической позиции через явную таблицу соответствия символов, заданную литералами в коде, — ни `locale`, ни `LANG`, ни системные настройки раскладки не читаются, а расширенные keyboard protocol (например Kitty) не используются, поэтому char-level таблица — единственный работающий в этом проекте механизм fallback. Клавиша `l` переключает язык всего интерфейса между EN и RU одним нажатием и с
любого экрана, включая открытый оверлей: заголовки колонок и строку подсказки
хоткеев в списке, оверлеи Filter/Settings/Columns, вкладки и подписи полей
экрана Model Detail и все 6 секций Help — а не только текст справки. Следом за
языком переключается и текст ручной заметки (Note) на экране деталей: под EN
показывается перевод из `notes.yaml` (`note.en`), а если для модели он ещё не
написан, экран без отдельной пометки показывает русский текст — точно так же,
как выглядела заметка до появления перевода. Task fit в TUI показывается только компактными кодами. Последнюю колонку нельзя снять. Клавиши `Enter` или `→` открывают экран деталей выделенной модели — производитель, дата релиза (абсолютная и относительная), тир, контекст, полная цена вместе с длинноконтекстным тарифом, обе оценки отдельными подписанными блоками (SWE-bench Verified в процентах и LMArena в Elo, никогда не смешиваются), task fit, ручная заметка и вендорское описание с переносом по словам; `Esc`, `←` или `h` возвращают к списку на ту же строку, а `↑↓`, `PgUp/PgDown` и `Home/End` внутри экрана прокручивают текст. На экране деталей также показаны ссылка на карточку модели на `openrouter.ai` (строится из `canonical_slug` каталога) и — только у моделей, у которых он есть, — ссылка на репозиторий HuggingFace; подписи полей, заголовки блоков, ссылки и `н/д` выделены цветом, но раскладка при этом не меняется ни на один символ. `--refresh-interval 0` отключает автоматическое обновление, ручное `R` остаётся доступным. Для локального запуска достаточно `data_dir`; `default_output` нужен только для live refresh.

Клавиша `o` открывает окно Settings: в нем можно переключить ranking и score source, отредактировать текущий structured filter и увидеть выбранные колонки. Смена score source читает локальный snapshot и не требует сети. `?` и `F1` открывают один и тот же секционный help-overlay; `?` сразу показывает секцию `Hotkeys` (2), а `F1` — `Overview` (0).

Основные хоткеи main-контекста: `l` — язык EN/RU; `p` — cycle availability `any→free→paid→any`; `v` — переключить layout `all↔top-paid-free`; `q` — сортировка по quality; `r` — по q/p; `s` — cycle sort; `S` — обратный порядок; `m` — переключить ranking `tier↔mixed`; `M` — переключить вид «Мои оценки»/«My ratings» (персональный рейтинг); `n` — переключить последнюю колонку `task-fit↔note`; `R` — ручное обновление; `c` — columns overlay; `f` — filter overlay; `o` — settings overlay; `F1`/`?` — help с 6 секциями `Overview/Score Sources/Hotkeys/Filters/Model Detail/Methodology`; `/` — search. Оверлеи имеют идентификаторы `""` (main list), `detail`, `settings`, `columns`, `filter` и `help`; `/` в main list открывает input-режим `search`, а `/` внутри help — `help-search`.

В structured filter TUI поддерживается `copyright_guardrail:enforces`, `copyright_guardrail:bypasses,unknown` и другие CSV-комбинации этих трех значений. Пустое или отсутствующее значение модели отображается и фильтруется как `unknown`; статус не выводится из `license`.

Справка TUI занимает весь viewport и прокручивается клавишами ↑/↓ (или `j`/`k`), `Home`/`End` (или `g`/`G`) и `PgUp`/`PgDown`; `/` открывает поиск по тексту справки: набираемый запрос сразу виден отдельной строкой `/ …_` внизу экрана, как в основном списке, а найденные вхождения выделяются цветом в тексте справки. `Enter` переходит к следующему совпадению, а `Esc` или `?` закрывают открытый help. В верхней строке TUI показывается RFC3339-время последнего успешного обновления данных.

Для cron доступен `scripts/cron-refresh.sh`. Он считает новый операционный день с 06:00 по локальному времени и не запускает `refresh`, если snapshot уже успешно обновлён в этот день. `updated_at` используется как точное время последней публикации; старые snapshot без этого поля поддерживаются через `fetched_at`.

Для macOS доступен пользовательский LaunchAgent без root-доступа. Он запускает тот же
`cron-refresh.sh` каждые 15 минут через `StartInterval=900`; `RunAtLoad=false`. Первый 15-minute tick
после 06:00 по local time выполняет refresh, если snapshot ещё не обновлялся в текущий
операционный день. Последующие ticks до следующего 06:00 пропускаются той же проверкой
snapshot/cutoff в `cron-refresh.sh`. Если Mac спал в момент запуска, launchd может выполнить
missed job при следующей возможности; проверка snapshot всё равно не позволит выполнить
больше одного refresh за операционный день.
Параметры сохраняются в plist, поэтому job не зависит от текущего каталога:

```bash
./scripts/launchd-refresh.sh install
./scripts/launchd-refresh.sh status
./scripts/launchd-refresh.sh start  # ручной запуск сейчас
./scripts/launchd-refresh.sh uninstall
```

Установка идемпотентна: перед `bootstrap` существующая версия job отключается через
`bootout`, поэтому дубликаты не остаются. Plist устанавливается в
`~/Library/LaunchAgents/com.openrouter.model-tracker.refresh.plist`, логи пишутся в
`~/Library/Logs/openrouter-refresh.log`. Значения по умолчанию для бинарника, конфига,
data directory и output совпадают с cron workflow: `bin/openrouter` в checkout,
`~/.config/openrouter/config.yaml`, root checkout и `docs/openrouter-model-comparison.md`.
Их можно задать при установке через `OPENROUTER_BIN`, `OPENROUTER_CONFIG`,
`OPENROUTER_DATA_DIR`, `OPENROUTER_OUTPUT`; значения с пробелами поддерживаются.
Для проверки plist без launchd используйте `OPENROUTER_LAUNCHD_DRY_RUN=1 ... install`
или `make openrouter-launchd-refresh-check`. `validate` проверяет сгенерированный plist через
`plutil`.

Безопасная установка для macOS добавляет только собственную строку и не удаляет существующие записи пользователя:

```bash
./scripts/cron-refresh.sh install
```

Команда идемпотентна. Она устанавливает почасовой запуск, поэтому пропуск одного запуска не откладывает обновление до следующего дня; скрипт сам не выполняет больше одного refresh за операционный день. Лог записывается в `~/Library/Logs/openrouter-refresh.log`.

Если нужен ручной вариант, для запуска каждый час:

```cron
0 * * * * /path/to/openrouter-model-tracker/scripts/cron-refresh.sh >> "$HOME/Library/Logs/openrouter-refresh.log" 2>&1
```

Пути можно переопределить переменными `OPENROUTER_CONFIG`, `OPENROUTER_DATA_DIR`, `OPENROUTER_OUTPUT` и `OPENROUTER_BIN`.

Сам `.md` — билд-артефакт. Правки в нём не переживут следующий прогон.

`refresh` сохраняет в `model-snapshot.json` (версионированный файл в корне каталога данных,
не в `cache/`) полный набор slug'ов каталога как
baseline. `check` сравнивает живой каталог с этим baseline, но не изменяет его, поэтому
один и тот же delta остаётся видимым до следующего успешного `refresh`; повторный
`refresh` фиксирует новый baseline и убирает уже обработанные сообщения. Старые snapshot-файлы
без `catalog_slugs` поддерживаются: первый `check` не считает весь текущий каталог новым,
а baseline появится после успешного обычного `refresh`. `ignore-candidates.txt` по-прежнему
фильтрует только кандидатов ручной карты и не скрывает изменения полного каталога.

`refresh` после успешного live lookup цен добавляет observation в отдельное versioned-хранилище
`cache/price-history.json`. Observation содержит UTC timestamp и числовые поля цены, контекст и
long-context override для каждого slug; история ограничена последними 365 наблюдениями.
`document`, `last-run snapshot` и `price-history` подготавливаются и публикуются через общий локальный
rollback-протокол с попыткой восстановить уже заменённые файлы при обычной ошибке. Каждый из трёх
артефактов публикуется отдельным `rename`; обычный process crash между этими rename теоретически
может оставить mixed generation, и rollback-протокол не является crash-safe транзакцией. Если подготовка history не удалась, основное состояние
не продвигается без соответствующего observation. Ошибки benchmark-источников не мешают сохранению цен, но fallback-цены,
`check` и `refresh --dry-run` observation не создают. `check` сравнивает live-цены с последним
сохранённым observation и остаётся read-only; в выводе видны base input/output/context и long-context
threshold/override input/output, включая изменения только override-полей. Если истории нет, изменение
цен не показывается.

`check` и `refresh --dry-run` не изменяют domain snapshot, `price-history.json` и generated document.
При этом HTTP cache может обновиться из-за сетевого чтения. HTTP metadata содержит SHA-256 body;
повреждённая, несовпадающая или legacy metadata без digest считается cache miss и не используется
как свежий ответ.

Например: `openrouter history --model openai/gpt-5.6-luna --since 2026-08-01 --format tsv`.
Кэшированные файлы из `cache/` (HTTP cache, `price-history.json`) не добавляются в Git.
`model-snapshot.json` — версионированные вычисленные данные о моделях (цены, контекст, оценки,
provenance) — трекается в Git и лежит в корне репозитория, рядом с `model-map.tsv`.

## Выделение текста в `omt tui`

В TUI зажмите левую кнопку мыши и перетащите курсор по непустому видимому тексту.
При включённом terminal mouse reporting и доставленном событии release после отпускания
выделение копируется в системный clipboard. Клавиша `y`
повторно копирует сохранённое выделение. Оно переживает redraw, анимацию,
длительный refresh, async-результат clipboard и завершение toast; release
копирует snapshot кадра, на котором началось выделение, без ANSI-кодов и правого
padding.

Новое выделение, клавиатурная навигация и переход в новый экран сбрасывают старое
выделение. В `help`, `detail`, `columns`, `settings` и `filter` мышь выделяет
текст текущего окна. Поля ввода сохраняют обычную обработку клавиш.

Копирование сначала использует `atotto/clipboard`, затем отправляет OSC52 как
fallback, если terminal clipboard backend недоступен и терминал поддерживает OSC52;
внутри tmux сохраняется passthrough-обёртка. Успех OSC52 зависит от поддержки терминалом
и доступности writer'а. OSC52-последовательность выводится через общий synchronized writer,
переданный и Bubble Tea renderer, и clipboard fallback: отдельные вызовы `Write` не
перемешиваются. Это не обещает атомарность на уровне терминала или гарантию доставки
командой-обёрткой. Если terminal mouse reporting, release, непустая видимая область или
clipboard backend/OSC52 недоступны, копирование не гарантируется и TUI показывает результат
в status.

## Task-fit-фильтр

Внутри одного `task_fit:K1,K2,...` значения объединяются через OR. Повторные `task_fit:` предикаты объединяются через AND. Допустимы `implement`, `plan`, `research`, `debug`, `audit`, `refactor`, `test`; `task_fit:` выбирает модели без назначенного task fit. Все остальные предикаты также объединяются через AND.

## Tier-фильтр

`tier:VALUE[,VALUE...]` означает точное членство в одном или нескольких tiers (`tier:opus,haiku` — Opus или Haiku). `(any)` в TUI означает отсутствие tier-предиката. Значение `free` остаётся допустимым в сохранённом/CLI-синтаксисе и выбирает только `free`, но не предлагается среди видимых чипов TUI.

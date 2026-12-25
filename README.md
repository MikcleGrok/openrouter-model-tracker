# openrouter-model-tracker

CLI/TUI для сравнения AI-моделей на OpenRouter по качеству и цене.

`openrouter-model-tracker` собирает живой каталог моделей OpenRouter (цены,
контекст) и сопоставляет его с независимыми оценками качества — SWE-bench
Verified (vals.ai и swebench.com) и LMArena Elo, — затем ранжирует платные
модели по метрике «качество/цена» и раскладывает их по тирам, ориентированным
на Claude Opus/Sonnet/Haiku. Сопоставление строк с разных сайтов проходит через
ручную curated-карту `model-map.tsv` и structured identity gate, а не fuzzy-match по
имени: отсутствие записи в карте не скрывает модель каталога и не даёт ей benchmark-оценку.
Данные доступны и в интерактивном TUI,
и как plain-text CLI-таблица, и как готовый Markdown-отчёт.

## Скриншоты

Короткий тур по TUI: главный экран с ранжированной таблицей → переключение
источника оценки (`Space`, SWE-bench/Arena) → карточка модели → переключение
фильтра доступности (`p`, paid/free) на бесплатные модели — без выхода из
приложения:

![TUI: главная таблица, переключение SWE-bench/Arena, карточка модели, переключение на бесплатные модели](docs/assets/tui-demo.gif)

## Возможности

- Три независимых источника данных: цены и контекст — из публичного
  OpenRouter API; качество — SWE-bench Verified (vals.ai, swebench.com) и
  LMArena Elo, независимая оценка отдельно от вендорской.
- Ранжирование платных моделей по метрике «качество/цена» (mixed-utility) с
  тирами относительно Claude Opus/Sonnet/Haiku; настраиваемая ranking-формула.
- Интерактивный TUI (`openrouter tui`): сортировка, structured-фильтры,
  детальная карточка модели, переключение источника оценки (SWE-bench/Arena) и
  доступности (paid/free) прямо в интерфейсе.
- Тот же движок как plain-text CLI-таблица (`openrouter table`) — без сети, для
  скриптов и пайпов.
- Настраиваемые фильтры, ranking-формула, иконки производителей, хоткеи и шаги
  редактора фильтра — всё через пользовательский `config.yaml`, без пересборки.
- История цен и live benchmark observations (`openrouter history`) и отчёт об
  изменениях каталога (`openrouter check`) поверх того же локального снимка.

## Методология

Каждая строка таблицы собрана из трёх независимых источников: живая цена и
контекст из каталога OpenRouter, независимый benchmark score (SWE-bench
Verified с vals.ai/swebench.com или LMArena Elo — никогда оба сразу) и
ручной Claude-relative tier. Строка с лидерборда попадает в оценку модели
только через явное сопоставление в `model-map.tsv` — никогда по похожести
имён, — а платные модели ранжируются по «качество/цена» с настраиваемой
value-формулой. Полное описание identity-gate, трёх измерений качества и
формулы ранжирования — в [docs/methodology.md](docs/methodology.md).

## Установка

Для macOS и Linux — публичный Homebrew tap:

```bash
brew install mikclegrok/tools/openrouter-model-tracker
```

Homebrew устанавливает canonical `openrouter` и короткий alias `omt` как один
и тот же executable. CLI также принимает legacy-имя `openrouter-model-tracker`.
Обновление до новой версии:

```bash
brew upgrade mikclegrok/tools/openrouter-model-tracker
```

Без Homebrew, или на других платформах, — штатная локальная установка через
Makefile (нужен Go 1.26.5 или новее, см. `go.mod`):

```bash
git clone https://github.com/MikcleGrok/openrouter-model-tracker.git
cd openrouter-model-tracker
make install
```

По умолчанию canonical бинарник устанавливается как `/usr/local/bin/openrouter`,
а управляемый symlink `/usr/local/bin/omt` указывает на него. Поэтому `omt`
и `openrouter` всегда имеют одинаковую версию. Каталог
можно изменить без username-specific путей: `PREFIX` задаёт корень, а при
отсутствии явного `BINDIR` используется `$PREFIX/bin`. Явный абсолютный
`BINDIR` является самостоятельным target и может находиться вне `PREFIX`.
`VERSION` по
умолчанию равен точной версии tag checkout или `0.0.0-dev` для checkout без
exact tag; при явном `VERSION` это значение внедряется в бинарник и полностью
проверяется до атомарной замены. `TARGET` позволяет выбрать Go package для сборки.

Локальная установка также генерирует Bash completion из того же временного
бинарника и устанавливает его в `$(COMPLETIONDIR)/openrouter` по умолчанию
(`/usr/local/share/bash-completion/completions/openrouter`). Рядом создаются
управляемые loader symlink для `omt` и `openrouter-model-tracker`. `COMPLETIONDIR`
можно явно задать абсолютным путём, независимо от `BINDIR`. `install`, `upgrade`,
`reinstall` обновляют completion, а `uninstall` удаляет только файлы с валидным
checksum marker; unmanaged или изменённые файлы сохраняются.

При установке или переустановке через локальную Homebrew formula Bash completion
генерируется и устанавливается автоматически:

```bash
brew install bash-completion@2
brew install --HEAD local/tap/openrouter
brew reinstall local/tap/openrouter   # обновить бинарник и completion
```

Один раз убедитесь, что установленный `bash-completion@2` загружает каталог completion
Homebrew при старте Bash. Например, добавьте в `~/.bash_profile`:

```bash
if [ -r "$(brew --prefix)/etc/profile.d/bash_completion.sh" ]; then
  source "$(brew --prefix)/etc/profile.d/bash_completion.sh"
fi
```

На Apple Silicon startup script обычно находится в `/opt/homebrew/etc/profile.d/bash_completion.sh`.
На Intel macOS и Linux путь может отличаться; используйте значение, которое возвращает
`brew --prefix`. После первоначальной настройки перезапустите shell или загрузите этот
startup script вручную. Последующая установка или переустановка обновляет completion-файл,
но не изменяет уже запущенную shell-сессию автоматически.

Для постоянной установки на Linux от имени пользователя:

```bash
make install PREFIX="$HOME/.local" BINDIR="$HOME/.local/bin"
make upgrade PREFIX="$HOME/.local" VERSION=1.15.0
make reinstall PREFIX="$HOME/.local"
make uninstall PREFIX="$HOME/.local"
make install-smoke
```

`install`, `upgrade` и `reinstall` собирают бинарник во временный каталог и пишут
canonical binary и alias в один `BINDIR`; временные файлы удаляются после завершения. `PREFIX` и
конечный `BINDIR` обязательны, непусты и должны быть абсолютными; явный `BINDIR`
независим от `PREFIX` и может находиться вне него. На один `BINDIR` берётся bounded
lock, поэтому параллельные установки сериализуются, а ожидание завершается ошибкой
через 60 секунд. Все проверки source/version/help/target/path выполняются до замены.
После preflight binary и symlink заменяются атомарно под одним lock; alias создаётся только как `omt -> openrouter`. Существующий regular `omt`, directory или symlink на другой объект считается unmanaged: install отклоняется и ничего не удаляет. Для documented migration принимается также только Homebrew-owned symlink вида `../Cellar/openrouter/<числовая-версия>/bin/omt` (или тот же target с абсолютным prefix), если его target исполняемый; произвольные symlink и dangling symlink не принимаются. Sidecar marker обновляется отдельно под lock с rollback при ошибке, где это возможно; installer
`$(BINDIR)/openrouter.openrouter-owner` имеет mode 600 и содержит identifier, точный destination
и версию. `uninstall` удаляет binary только при валидном marker с совпадающим destination;
отсутствующий marker оставляет файл и возвращает WARN с exit 0, невалидный marker оставляет
оба объекта и возвращает ошибку.
Все компоненты destination проверяются на symlink traversal по canonical path.
На exact tag грязный checkout с release `VERSION` отклоняется, чтобы изменённый
исходный код не выдавался за release.
`uninstall` никогда не удаляет немаркированный или Homebrew-managed файл
`$(BINDIR)/openrouter` и сохраняет unmanaged/mismatched `omt`. `install-smoke` использует
временный PREFIX, проверяет `--version`, `version` и `--help`, и не изменяет
системную установку. Homebrew остаётся отдельным внешним каналом: `make
verify-release` и `make homebrew-reinstall` проверяют локальный disposable tap,
но local installer от Homebrew не зависит. Symlink rejection является best-effort:
lock с уникальным owner token уменьшает concurrent race; cleanup удаляет lock только при
совпадении token, но shell-проверки TOCTOU не защищают от злонамеренной
замены каталога между проверкой и операцией.

После клонирования полезно выполнить `make install-hooks` — это включает pre-commit
проверку, которая блокирует коммит приватных ключей и credentials в отслеживаемых файлах.

## Документация

Локальная разработка, полный список команд, Makefile-таргеты, релиз-процесс и файлы, которые правятся руками, — в [docs/reference.md](docs/reference.md).

## Локальный release и external signing

Канонический локальный flow не требует `COSIGN_PRIVATE_KEY`: `make release-check`
и `make release-local` проверяют сборку, checksum, SBOM и локальные артефакты.
`PROVENANCE_PROFILE=local` (значение по умолчанию) и `candidate` печатают короткий
`NOT APPLICABLE`, завершаются с кодом 0 и не вызывают `cosign`, не создают
signed/provenance или published evidence.

Подписывание и публикация относятся к отдельному внешнему профилю:
`PROVENANCE_PROFILE=external` (также принимается `published`). Он fail-closed:
без cosign, public key или полного набора evidence команда завершается с
ненулевым кодом. Read-only verification не требует `COSIGN_PRIVATE_KEY`;
приватный ключ нужен только для `make sign` и `make attest`. Оба профиля
проходят один и тот же полный verification path, включая `cmd/evidencecheck`.
`codesign` identity `uni-release-selfsign` не является cosign
ключом, secret `openrouter-model-tracker/cosign-key` не создаётся. Тег
`v1.14.37` этим профилем не объявляется подписанным и не перепривязывается.

---
created: 2026-11-28
status: draft
type: feature
size: L
interface: [tui, cli]
---

# User Spec: Replication and recovery area — one pass

## Что делаем

За один проход по replication/recovery-области расширяем существующий экран `replslots` четырьмя полями PostgreSQL 19, добавляем live-only экраны `subscription` (PG 15+) и `recovery` (PG 19), объединяя их version-aware циклом `o` и меню `O`. В тестовый контур добавляем настоящий PG 19 standby, а обязательную пересборку образа используем для перехода PG 19 с beta-репозитория на stable. Существующие записи `replslots`, включая старые PG 19-архивы и смешанные раскладки, должны оставаться корректно читаемыми через `report -L`.

## Зачем

Сейчас pgcenter показывает retained WAL и логическое декодирование, но не отвечает на следующие инцидентные вопросы без перехода в `psql`:

- превышает ли декодирование `logical_decoding_work_mem` прямо сейчас;
- почему синхронизация слота была пропущена и как давно;
- какие apply/sync errors и конфликты происходят у конкретной подписки;
- что реплика воспроизвела, где находится граница replay и не поставлено ли восстановление на паузу.

Новые счётчики показываются как дельты за интервал, чтобы отличать продолжающуюся проблему от старого накопленного итога. Побочный результат инфраструктурной работы — реальные, а не substitution-only проверки standby-путей `replslots` и verbose replication-агрегатов, что позволяет закрыть техдолг [006] и [010].

## Пользовательские истории

- **US-1:** Как DBA, я хочу видеть рост `mem_exceeded` за интервал, чтобы понять, что логическое декодирование продолжает упираться в `logical_decoding_work_mem`.
- **US-2:** Как DBA синхронизированного standby, я хочу видеть дельту `slotsync_skips`, `skip_age` и `skip_reason`, чтобы понять, что синхронизация слота не выполняется и по какой причине.
- **US-3:** Как DBA логической репликации, я хочу видеть apply/sync errors и конфликты каждой подписки за интервал, чтобы определить подписку и тип происходящей проблемы.
- **US-4:** Как DBA standby на PG 19, я хочу видеть replay LSN/TI, возрасты последней транзакции и текущего chunk, а также `pause_state`, чтобы оценить состояние восстановления.
- **US-5:** Как DBA, разбирающий инцидент постфактум, я хочу открыть любой поддерживаемый `replslots`-архив после обновления pgcenter, чтобы не потерять старые доказательства и не получить cross-layout дельты.
- **US-6:** Как пользователь PG 14–18, я хочу, чтобы клавиша `o` сохраняла привычное поведение и не приводила меня на неподдерживаемые экраны, а меню явно объясняло требования новых экранов.

### Пользовательские сценарии

**Сценарий 1: логическое декодирование продолжает сбрасываться на диск**

1. DBA на PG 19 нажимает `o` и видит привычный `replslots`, отсортированный по `retained,KiB` убыванием.
2. Горизонтально переходит к новым колонкам: у логического слота `mem_exceeded` больше нуля в нескольких последовательных интервалах.
3. Результат: проблема происходит сейчас, а не только накопилась historically; DBA принимает решение о настройке `logical_decoding_work_mem`.

**Сценарий 2: синхронизация слота пропускается**

1. DBA открывает `replslots` на PG 19 standby.
2. У synced logical slot растёт `slotsync_skips`, а `skip_reason` объясняет последний пропуск и `skip_age` показывает его возраст.
3. Результат: DBA получает причину и актуальность пропуска без ручного запроса двух системных представлений.

**Сценарий 3: у подписки начались конфликты**

1. DBA нажимает `o` на `replslots`, затем `o` ещё раз и попадает на `subscription`.
2. Строки отсортированы по `apply_errors` убыванием; нужную подписку можно найти по `subname` и отфильтровать штатным `/`.
3. Видны ненулевые дельты конкретных конфликтов, например `update_missing` или `update_deleted` на PG 19.
4. Результат: DBA знает подписку и класс текущего конфликта; нулевые дельты остальных подписок означают отсутствие событий за интервал.

**Сценарий 4: standby поставлен на паузу**

1. DBA на PG 19 выбирает `recovery` через `o` или `O`.
2. Видит одну строку `Recovery`, `pause_state=paused`, replay LSN/TI и возрасты последней транзакции и текущего chunk.
3. После `pg_wal_replay_resume()` состояние возвращается к `not paused`.
4. Результат: пауза и её снятие видны непосредственно в pgcenter; promotion в приёмочном сценарии не выполняется.

**Сценарий 5: отчёт по архиву, созданному до обновления**

1. DBA запускает `pgcenter report -L -f old-pg19.tar` над архивом с прежними 15 колонками.
2. Отчёт использует legacy-раскладку и прежний диффуемый диапазон, печатает прежние заголовки и корректные дельты.
3. В смешанном архиве первый sample новой раскладки становится новой baseline, а следующий sample даёт дельты только внутри неё.
4. Результат: нет panic, выхода за границы строки, устаревших заголовков/ширин или сортировки по неправильной колонке.

**Сценарий 6: кластер без новых системных представлений**

1. На PG 14 пользователь нажимает `o` любое число раз: открывается только `replslots`.
2. `O` показывает `subscription — requires PostgreSQL 15` и `recovery — requires PostgreSQL 19`.
3. Выбор недоступного пункта не переключает экран и не приводит к repeating unsupported-statistics error.
4. Результат: старое поведение сохранено, требования новых возможностей видны явно.

## Интерфейс

### UI

#### Экран `replslots`

На PG 14–18 запрос, 15 колонок, их порядок и `DiffIntvl {6,13}` не меняются. На PG 19 экран имеет 19 колонок:

| # | Колонка | Источник и отображение |
|---:|---|---|
| 0 | `slot_name` | без изменений |
| 1 | `slot_type` | без изменений |
| 2 | `active` | без изменений |
| 3 | `wal_status` | без изменений |
| 4 | `retained,KiB` | без изменений; default sort DESC |
| 5 | `safe,KiB` | без изменений |
| 6 | `spill_txns` | дельта, без изменений |
| 7 | `spill_count` | дельта, без изменений |
| 8 | `spill,KiB` | дельта, без изменений |
| 9 | `stream_txns` | дельта, без изменений |
| 10 | `stream_count` | дельта, без изменений |
| 11 | `stream,KiB` | дельта, без изменений |
| 12 | `total_txns` | дельта, без изменений |
| 13 | `total,KiB` | дельта, без изменений |
| 14 | `mem_exceeded` | `pg_stat_replication_slots.mem_exceeded_count`, дельта |
| 15 | `slotsync_skips` | `pg_stat_replication_slots.slotsync_skip_count`, дельта |
| 16 | `skip_age` | `date_trunc('seconds', now() - slotsync_last_skip)`; NULL пусто |
| 17 | `skip_reason` | `pg_replication_slots.slotsync_skip_reason`; NULL пусто |
| 18 | `stats_age` | существующее значение, последняя колонка; NULL пусто |

`DiffIntvl` на PG 19 — `{6,15}`. Оба новых счётчика оборачиваются `coalesce(...,0)`, как существующие восемь: физические слоты отсутствуют в `pg_stat_replication_slots`, а NULL внутри diff-диапазона не должен прерывать sample. `skip_age` и `skip_reason` находятся вне диапазона. Источник причины — именно `pg_replication_slots`, а не stats-представление.

Существующая сортировка по `retained,KiB` убыванием, фильтры, горизонтальная прокрутка и standby-aware retained WAL сохраняются.

#### Экран `subscription`

Многострочный live-only экран, одна строка на каждую подписку, включая подписки с нулевыми дельтами. Первая видимая колонка — `subname`; сопоставление строк между samples выполняется по `subid`, поэтому переименование подписки не разрывает историю. Default sort — `apply_errors` DESC, ничьи детерминированы по `subname`.

Все счётчики показываются как дельты за интервал. Накопленные итоги отдельно не дублируются. `stats_age` вычисляется как `date_trunc('seconds', now() - stats_reset)` и остаётся пустым при NULL.

| # | PG 15/16 | PG 17/18 | PG 19 |
|---:|---|---|---|
| 0 | `subname` | `subname` | `subname` |
| 1 | `subid` | `subid` | `subid` |
| 2 | `apply_errors` | `apply_errors` | `apply_errors` |
| 3 | `sync_table_errors` | `sync_table_errors` | `sync_table_errors` |
| 4 | `stats_age` | `insert_exists` | `sync_seq_errors` |
| 5 | — | `update_origin_differs` | `insert_exists` |
| 6 | — | `update_exists` | `update_origin_differs` |
| 7 | — | `update_missing` | `update_exists` |
| 8 | — | `delete_origin_differs` | `update_missing` |
| 9 | — | `delete_missing` | `delete_origin_differs` |
| 10 | — | `multiple_unique_conflicts` | `delete_missing` |
| 11 | — | `stats_age` | `multiple_unique_conflicts` |
| 12 | — | — | `update_deleted` |
| 13 | — | — | `stats_age` |

Соответствие каталогу:

- `apply_errors` ← `apply_error_count` на PG 15–19;
- `sync_table_errors` ← `sync_error_count` на PG 15–18 и `sync_table_error_count` на PG 19;
- `sync_seq_errors` ← `sync_seq_error_count` на PG 19;
- конфликты выводятся без префикса `confl_`: например, `update_deleted` ← `confl_update_deleted`;
- `DiffIntvl`: PG 15/16 `{2,3}`, PG 17/18 `{2,10}`, PG 19 `{2,12}`;
- `UniqueKey` указывает на `subid` (колонка 1), `OrderKey` — на `apply_errors` (колонка 2), DESC.

#### Экран `recovery`

Одностроковый live-only snapshot на PG 19, ничего не диффует (`DiffIntvl {0,0}`). Сырое представление возвращает не более одной строки.

| # | Колонка | Источник и отображение |
|---:|---|---|
| 0 | `source` | литерал `Recovery` |
| 1 | `pause_state` | `pause_state`: `not paused`, `pause requested`, `paused` |
| 2 | `promote_triggered` | boolean как `true`/`false` |
| 3 | `replayed_read` | `last_replayed_read_lsn`; NULL пусто |
| 4 | `replayed_end` | `last_replayed_end_lsn`; NULL пусто |
| 5 | `replayed_tli` | `last_replayed_tli`; NULL пусто |
| 6 | `replay_end` | `replay_end_lsn`; NULL пусто |
| 7 | `replay_end_tli` | `replay_end_tli`; NULL пусто |
| 8 | `last_xact_age` | секундный возраст `recovery_last_xact_time`; NULL пусто |
| 9 | `chunk_age` | секундный возраст `current_chunk_start_time`; NULL пусто |

На primary и под ролью без `pg_read_all_stats` представление возвращает ноль строк без SQL-ошибки. Экран остаётся доступным по версии и показывает пустую таблицу. При каждом входе статический `View.Msg` объясняет: `Show recovery statistics (visible in recovery with pg_read_all_stats)`. Это существующее двухсекундное поведение подписи `archiver`/`pg_stat_io`, а не новый persistent empty-state renderer. `pg_monitor` наследует необходимое право.

#### Навигация `o` / `O`

- С любого постороннего экрана `o` открывает `replslots`.
- PG 14: `o` всегда остаётся на `replslots`.
- PG 15–18: `o` циклит `replslots → subscription → replslots`.
- PG 19: `o` циклит `replslots → subscription → recovery → replslots`.
- `O` открывает меню из трёх пунктов: `pg_replication_slots`, `pg_stat_subscription_stats`, `pg_stat_recovery`.
- Недоступные по версии пункты видимы с суффиксами `— requires PostgreSQL 15` или `— requires PostgreSQL 19`. Их выбор печатает объяснение, не отправляет view switch, не снимает pause и не вызывает generic unsupported-statistics error.
- На PG 19 primary пункт `recovery` доступен: версия известна, а recovery/privilege состояние не превращается в новый capability-gate.
- Каждый успешный вход печатает caption соответствующего экрана ровно один раз и на пути `o`, и на пути `O`.
- Встроенная помощь описывает цикл `o` и меню `O`.

### CLI

Новых флагов нет. Существующий `pgcenter report -L` и `pgcenter report -d -L` продолжают обозначать `replslots`; `subscription` и `recovery` не получают record/report режимов.

`report -L` обязан различать три ситуации:

1. прежняя 15-колоночная раскладка PG 14–18 — существующее поведение;
2. legacy PG 19 с точным pre-feature списком из 15 колонок — использовать legacy `Ncols=15` и `DiffIntvl {6,13}`, несмотря на записанную версию 19;
3. новая PG 19-раскладка из 19 колонок — использовать `Ncols=19` и `DiffIntvl {6,15}`.

Для смешанного same-version архива смена точного списка колонок является replay boundary: первый sample новой раскладки только задаёт baseline и переустанавливает заголовки, ширины и sort state; второй sample той же раскладки даёт дельты. Работают оба направления old→new и new→old. Если запрошенная `-o` колонка появляется, она разрешается против новой раскладки; если исчезает, сортировка возвращается к seed `retained,KiB` DESC.

`report -d -L` описывает новые колонки и то, что `mem_exceeded`/`slotsync_skips` являются дельтами, а `skip_age`/`skip_reason` — абсолютными snapshot-полями. Как и существующие describe-описания, текст не версионно-зависим.

## Как должно работать

### Основной сценарий

1. Пользователь нажимает `o`; pgcenter выбирает следующий экран с учётом версии сервера.
2. `replslots` выполняет прежний hybrid query на PG 14–18 или расширенный на PG 19 и вычисляет дельты всех десяти числовых счётчиков только внутри своей раскладки.
3. `subscription` выбирает одну из трёх версионных раскладок, сопоставляет строки по `subid` и показывает все подписки с дельтами ошибок/конфликтов.
4. `recovery` показывает один snapshot на standby с правом `pg_read_all_stats`; на primary и без права результат пуст без SQL-ошибки.
5. `pgcenter record` исключает `subscription` и `recovery` с named live-only INFO, но продолжает записывать `replslots`; `report -L` выбирает раскладку по фактическому списку колонок, включая legacy PG 19.

### Граничные случаи и ошибки

- **Физический слот:** оба новых и восемь прежних diff-счётчиков равны `0`; `skip_age`, `skip_reason` и `stats_age` пусты, если их источник NULL.
- **Отсутствие slot-sync события:** `slotsync_skips=0`, `skip_age` и `skip_reason` пусты; это не подменяется нулевым возрастом или пустой строкой-значением.
- **Нет подписок:** `subscription` показывает пустую таблицу без специального сообщения. Наличие подписок с нулевыми дельтами строки не скрывает.
- **Переименование подписки:** строка остаётся той же по `subid`; новое `subname` отображается без потери корректного сопоставления.
- **Новая строка или сброс счётчика:** сохраняется существующее поведение diff-движка: новая строка сначала может показать сырые значения, reset может дать отрицательное/raw-looking значение. Отдельной коррекции в 019 нет.
- **Primary или недостаточно прав для recovery:** ноль строк, не ошибка; статическая подпись при входе объясняет оба условия видимости.
- **Ошибка запроса:** существующее поведение — текст ошибки в области таблицы и повторная попытка на следующем tick.
- **Nullable LSN/TI/age:** пустые ячейки, никаких нулевых LSN, TI или возрастов вместо отсутствующего значения.
- **Pause/resume recovery:** реальный standby проходит `not paused → paused → not paused`; `pg_wal_replay_resume()` выполняется в cleanup даже после провалившейся проверки. Promotion не индуцируется.
- **Ненулевые live-события:** subscription errors/conflicts, `mem_exceeded` и slotsync skip не индуцируются в общей приёмке. Их нулевые/NULL catalog-пути и числовая diff-семантика проверяются, но реальное событие не заявляется как покрытое.
- **Тестовый standby недоступ:** targeted test может defensively SKIP на старом локальном образе, но такой SKIP не засчитывается в приёмку. В новом CI-образе fixture preparation обязана падать, если standby не в recovery или не получил WAL.

## Критерии приёмки

### `replslots`

- [ ] **AC-1:** На PG 14–18 `replslots` сохраняет прежние 15 колонок, порядок, запрос и `DiffIntvl {6,13}`.
- [ ] **AC-2:** На PG 19 `replslots` показывает ровно 19 колонок в порядке из таблицы, с `mem_exceeded` и `slotsync_skips` на позициях 14/15 и `stats_age` последней.
- [ ] **AC-3:** PG 19 использует `DiffIntvl {6,15}`; обе новые числовые колонки являются дельтами и zero-filled для physical slots.
- [ ] **AC-4:** `skip_age` имеет секундную точность, `skip_reason` берётся из `pg_replication_slots`; оба поля вне diff и пусты при NULL.
- [ ] **AC-5:** Default sort остаётся `retained,KiB` DESC, а standby retained WAL исполняется на реальном PG 19 standby.

### `subscription`

- [ ] **AC-6:** На PG 15/16, 17/18 и 19 используются соответственно 5-, 12- и 14-колоночные раскладки из таблицы; PG 14 экран не поддерживается.
- [ ] **AC-7:** Все документированные для соответствующей версии apply/sync/conflict счётчики присутствуют; на PG 19 есть `sync_seq_errors` и `update_deleted`, источник последнего — `confl_update_deleted`.
- [ ] **AC-8:** `sync_table_errors` сохраняет одно display-имя на всех версиях, хотя источник PG 15–18 называется `sync_error_count`, а PG 19 — `sync_table_error_count`.
- [ ] **AC-9:** Счётчики показываются как дельты с `DiffIntvl {2,3}`, `{2,10}` и `{2,12}` соответственно; `stats_age` последняя, вне diff и пуста при NULL.
- [ ] **AC-10:** Показываются все строки подписок, включая нулевые; default sort — `apply_errors` DESC с детерминированными ничьими по `subname`.
- [ ] **AC-11:** Строки сопоставляются по `subid`, а не `subname`: после `ALTER SUBSCRIPTION ... RENAME` следующий sample сохраняет корректную identity и вычисление дельт.
- [ ] **AC-12:** Обычная роль без `pg_monitor` может выполнить запрос `subscription`; права проверены live, а не предположены по документации.

### `recovery`

- [ ] **AC-13:** На PG 19 standby с `pg_monitor` экран возвращает одну строку из 10 display-колонок в указанном порядке; ни одна колонка не диффуется.
- [ ] **AC-14:** `pause_state`, boolean и все nullable LSN/TI/age отображаются по контракту; NULL остаётся пустым.
- [ ] **AC-15:** На PG 19 primary и на standby под ролью без `pg_read_all_stats` запрос возвращает ноль строк без SQL-ошибки.
- [ ] **AC-16:** При каждом входе на `recovery` через `o` и через `O` caption с условиями `recovery` и `pg_read_all_stats` печатается ровно один раз; нового persistent renderer нет.
- [ ] **AC-17:** На реальном standby `pg_wal_replay_pause()` меняет отображение на `paused`, а `pg_wal_replay_resume()` возвращает `not paused`; standby остаётся resumed после теста.

### Навигация

- [ ] **AC-18:** `o` с постороннего экрана всегда открывает `replslots`; циклы соответствуют матрице PG 14 / PG 15–18 / PG 19.
- [ ] **AC-19:** `O` содержит три пункта; на PG 14 недоступны `subscription` и `recovery`, на PG 15–18 только `recovery`, на PG 19 доступны все.
- [ ] **AC-20:** Недоступный пункт имеет явный version suffix; выбор не переключает экран, не снимает pause и печатает объяснение вместо generic unsupported-statistics error.
- [ ] **AC-21:** Caption каждого успешно выбранного экрана печатается ровно один раз отдельно для hotkey и menu путей.
- [ ] **AC-22:** Встроенная помощь описывает `o,O` и соответствует фактически зарегистрированным keybindings.

### Record/report и совместимость

- [ ] **AC-23:** `subscription` и `recovery` имеют `NotRecordable: true`; `pgcenter record` исключает их до version filtering и печатает sorted named `not recordable (live TUI only)` INFO, не приписывая исключение неподдерживаемой версии.
- [ ] **AC-24:** В tar отсутствуют entries `subscription` и `recovery`, а `replslots` продолжает записываться; новых report flags нет.
- [ ] **AC-25:** Старые архивы PG 14–18 воспроизводятся `report -L` без изменений.
- [ ] **AC-26:** Old-only pre-feature PG 19-архив с точным legacy списком 15 колонок воспроизводится с legacy layout/diff interval, без panic, out-of-range indexing или попытки вычислить новые дельты.
- [ ] **AC-27:** New-only PG 19-архив использует 19-колоночную раскладку и корректные дельты всех десяти счётчиков.
- [ ] **AC-28:** Same-version old→new и new→old архивы имеют replay boundary: первый sample новой раскладки не диффуется, второй даёт корректные дельты; заголовки, ширины и sort state соответствуют текущей раскладке.
- [ ] **AC-29:** Для mixed replay проверены запрошенные `-o mem_exceeded`, `-o skip_reason` и исчезающая при new→old колонка: появившаяся разрешается заново, исчезнувшая возвращает seed `retained,KiB` DESC; stale index не используется.
- [ ] **AC-30:** `report -d -L` содержит описания четырёх новых полей и их delta/snapshot семантики.

### Standby, образ и регрессии

- [ ] **AC-31:** Тестовый образ создаёт PG 19 standby на отдельном порту, не меняет шесть существующих primary endpoints; readiness доказывает `pg_is_in_recovery()=true` и non-NULL `pg_last_wal_receive_lsn()`.
- [ ] **AC-32:** На standby физический слот с non-NULL `restart_lsn` создаётся, `replslots` с recovery-aware options исполняется и сканируется, слот удаляется в cleanup.
- [ ] **AC-33:** `OverviewReplicationLag` и `OverviewReplicationSlots` исполняются на standby с recovery-aware options; пустой aggregate допустим, SQL/scan ошибки — нет.
- [ ] **AC-34:** В CI логе named tests AC-31–AC-33 и AC-17 наблюдаются как PASS, не SKIP; только после этого tech debt [006] и [010] перемещается в Resolved с доказательствами.
- [ ] **AC-35:** Новый опубликованный `lesovsky/pgcenter-testing` образ устанавливает PG 19 из stable channel; beta source удалён, debt [017] закрыт, оба workflow используют один новый tag.
- [ ] **AC-36:** Полный gate зелёный в новом образе: race-enabled `make test` на PG 14–19, `make lint`, `make vuln`, build, существующий `testing/e2e.sh`, targeted standby tests и Docker build/smoke.

### Документация и известные ограничения

- [ ] **AC-37:** Обновлены built-in help, `report -d -L`, `docs/features-catalog.md`, release notes 0.12.0, roadmap 019 и project knowledge о новых экранах, раскладках, навигации и GA-образе.
- [ ] **AC-38:** Роадмап больше не описывает PG 19 GA как будущее событие; deployment/project knowledge содержит фактический новый image tag и standby endpoint.
- [ ] **AC-39:** Tech debt [029] и [035] расширены на новые server-controlled строки и поздно появляющиеся timestamp/reason значения; общий sanitizer и alignment renderer не меняются.
- [ ] **AC-40:** Ограничение проверки ненулевых live-событий явно записано: реальные subscription errors/conflicts, `mem_exceeded`, slotsync skip и promotion не индуцировались; zero/NULL fixtures не выдаются за такое покрытие.

## Ограничения

- Поддерживаемые версии — PG 14–19. `subscription` имеет `MinRequiredVersion=PG15`, `recovery` — `PG19`; старые code paths не удаляются.
- Новые экраны deliberately live-only до retrofit в 0.13.0. Существующий `replslots` recordable и не попадает под это исключение.
- Подписки показывают только дельты: прошлый накопленный итог ошибок на экране отсутствует. Это сознательный выбор в пользу текущей активности и согласованности с `replslots`.
- `recovery` не получает нового capability probing или persistent empty-state. Пустой результат может означать primary либо отсутствие `pg_read_all_stats`.
- Ненулевые subscription errors/conflicts, memory-exceeded и slotsync-события не входят в общую приёмку; promotion не выполняется из-за разрушительности для fixture.
- Для `connect=false` subscription fixture проверяются catalog row, версии, identity и diff-семантика, а не работа publisher/subscriber workers.
- Общие debt [020] (malformed archive dimensions), [029], [035] и [037] не исправляются. Legacy handling AC-26 касается только точного валидного pre-feature PG 19 `replslots` layout и не объявляется общей валидацией архивов.
- Новых Go-зависимостей, конфигурационных параметров и миграций базы нет.
- Публикация тестового образа — обязательный инфраструктурный gate, а не фоновое пожелание. До публикации локальные SKIP не считаются полной приёмкой.

## Риски

- **Old-only PG 19 replay:** расширение diff interval без legacy handling приводит к out-of-range indexing на валидном архиве. **Митигация:** точное legacy-layout распознавание и AC-26–AC-29.
- **NULL внутри diff:** physical slots или nullable counters могут прервать весь sample. **Митигация:** `coalesce(...,0)` только для числовых diff-полей; timestamp/reason/LSN вне diff.
- **Три subscription схемы:** проверка только PG 15 и PG 19 пропустит появление конфликтов в PG 17. **Митигация:** точные ordered field tests на каждой версии PG 15–19.
- **Зелёный SKIP:** unavailable standby создаст видимость покрытия. **Митигация:** fixture preparation fail на невалидном standby, named PASS evidence в CI, strict AC-34.
- **Общий standby остаётся paused или слот удерживает WAL:** последующие тесты получают изменённое состояние. **Митигация:** cleanup resume/drop при любом исходе и проверка восстановления состояния.
- **Образ собран, но не опубликован/не подключён в workflows:** CI продолжает проверять старое окружение. **Митигация:** один новый tag в обоих workflows, deployment docs и наблюдаемые named PASS.
- **Редкие дельты визуально исчезают следующим tick:** пользователь может не увидеть одноразовую ошибку. **Митигация:** ограничение задокументировано; cumulative/doubled layout отвергнут, live-only screen не обещает историю.

## Технические решения

- Диффуем `mem_exceeded` и `slotsync_skips` и добавляем explicit legacy replay, потому что текущая активность важнее упрощения report-кода; cumulative-only вариант отвергнут.
- Показываем все subscription counters соответствующей версии и используем три layout, потому что урезанный экран потерял бы заявленную диагностику конфликтов.
- Используем короткие стабильные display-имена, включая `sync_table_errors` на PG 15–19, а источники и переименование каталога фиксируем в спецификации и describe.
- `subname` видима первой, но `subid` является `UniqueKey`, потому что имя может меняться, OID — нет.
- Timestamps преобразуем в секундные ages и оставляем NULL пустым; сырые timestamps и дублирование timestamp+age отвергнуты.
- Цикл `o` и меню `O` version-aware по образцу [018]; недоступные пункты видимы, а не скрыты.
- Добавляем один PG 19 standby вместо шести primary/standby пар: этого достаточно для PG 19 recovery и обоих standby debt paths.
- Переводим PG 19 на stable packages во время обязательной пересборки, поскольку GA уже выпущен; сохранение beta source отвергнуто.
- `subscription` и `recovery` остаются `NotRecordable`; их формат не замораживаем до 0.13.0.

## Тестирование

**Unit-тесты:** точные selector layouts/ordered columns/DiffIntvl/UniqueKey для PG 14–19; navigation cycle/menu/keybindings/help; synthetic diff samples с ненулевыми значениями; old-only/new-only/mixed replay и sort re-resolution; recording exclusion membership/output. Тесты, защищающие legacy и version gates, должны падать при удалении соответствующей ветки, а не только проверять counts.

**Интеграционные тесты:** реальные PG 14–19 primaries; physical/logical slots; `connect=false` subscriptions на PG 15–19, включая rename; обычная роль для subscription; PG 19 primary/standby recovery visibility, `pg_monitor` и роль без права; pause/resume; standby physical slot и обе verbose overview queries. Standby roles, требующие CREATE/GRANT, подготавливаются на primary до base backup; на standby используется только SET/RESET ROLE.

**E2E-тесты:** существующий `testing/e2e.sh` остаётся обязательным regression gate и не объявляется покрытием новых TUI/standby путей. Для них выполняются targeted black-box сценарии и deterministic tmux-проверки на свежем `make build`. Полный gate завершается только в опубликованном GA-based образе.

## Как проверить

### Агент проверяет

| ID | AC | Тип | Дано | Делаю | Ожидаю |
|----|----|-----|------|-------|--------|
| SC-1 | AC-1–AC-5 | new | PG 14–19 primaries, physical/logical slots | Выполняю replslots selectors и два samples, сравниваю ordered fields и дельты | Прежняя раскладка до PG 18, 19 колонок на PG 19, zero-fill physical, корректные snapshot NULL и retained sort |
| SC-2 | AC-6–AC-12 | new | PG 15–19, `connect=false` подписка, обычная роль | Запрашиваю subscription на каждой версии, переименовываю подписку, повторяю sample | Три точные раскладки, все строки, subid identity, корректные дельты и доступ без pg_monitor |
| SC-3 | AC-13–AC-17 | new | PG 19 primary/standby, pg_monitor и роль без права | Сравниваю recovery на primary/standby/roles; выполняю pause/resume | Одна строка только у привилегированного standby, пустые primary/unprivileged без ошибки, paused→not paused и cleanup |
| SC-4 | AC-18–AC-22 | new | Свежий binary, tmux, PG 14/15/18/19 | Вхожу на экраны через `o`/`O`, выбираю disabled items, открываю help | Version-aware циклы, явные suffixes, отказ без switch, один caption на путь, help совпадает с bindings |
| SC-5 | AC-23–AC-24 | new | PG 19 и новый binary | Запускаю record, проверяю stdout и tar entries | Sorted named live-only INFO для новых экранов, нет их entries, replslots записан |
| SC-6 | AC-25–AC-30 | new/regression | Старые PG 14/19, new PG 19 и mixed old↔new synthetic archives | Запускаю `report -L`, `-d -L`, разные `-o` | Нет panic/cross-layout delta/stale sort; legacy и new layouts корректны, describe обновлён |
| SC-7 | AC-31–AC-34 | new | Новый GA-based test image, PG 19 primary/standby | Проверяю readiness, standby slot, replslots и обе overview queries; читаю named test results | Standby доказан, все запросы PASS не SKIP, cleanup выполнен, debt 006/010 закрыт по evidence |
| SC-8 | AC-35–AC-36 | regression | Опубликованный новый image tag в обоих workflows | Запускаю полный проектный gate и Docker build/smoke | PG 19 из stable, все проверки зелёные, прежние primary/E2E не регрессировали |
| SC-9 | AC-37–AC-40 | new | Финальная документация и tech-debt register | Сверяю документы с наблюдаемым поведением и сохранёнными test artifacts | Нет stale GA/version/recordability утверждений; ограничения и долги отражены честно |

### Пользователь проверяет

- На собственном кластере с реальной логической репликацией оценить, достаточно ли delta-only представления для рабочего разбора: накопленные итоги намеренно не показаны, а одноразовое событие видно только в своём интервале.
- На реальном synchronized standby при естественном slot-sync skip сверить `skip_reason` с PostgreSQL logs/`psql`; общая приёмка такое событие не создаёт.

## Post-implementation

Заполняется только во время `/skill:done`: фактические отклонения от исходной спецификации.

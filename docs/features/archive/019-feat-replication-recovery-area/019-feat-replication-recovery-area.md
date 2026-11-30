---
created: 2026-11-28
status: approved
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
- **US-5:** Как DBA, разбирающий инцидент постфактум, я хочу, чтобы существующий `report -L` после добавления PG 19-раскладки продолжал открывать старые, новые и смешанные `replslots`-архивы, чтобы не потерять старые доказательства и не получить cross-layout дельты.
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

На PG 14–18 запрос, 15 колонок, их порядок и дельты восьми существующих счётчиков не меняются. На PG 19 экран имеет 19 колонок:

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

Дельтами на PG 19 являются десять счётчиков с `spill_txns` по `slotsync_skips`; `skip_age`, `skip_reason` и `stats_age` остаются snapshot-полями. Оба новых счётчика оборачиваются `coalesce(...,0)`, как существующие восемь: физические слоты отсутствуют в `pg_stat_replication_slots`, а NULL внутри diff-диапазона не должен прерывать sample. Источник причины — именно `pg_replication_slots`, а не stats-представление.

Существующая сортировка по `retained,KiB` убыванием, фильтры, горизонтальная прокрутка и standby-aware retained WAL сохраняются.

#### Экран `subscription`

Многострочный live-only экран, одна строка на каждую подписку, включая подписки с нулевыми дельтами. Первая видимая колонка — `subname`; сопоставление строк между samples выполняется по `subid`, поэтому переименование подписки не разрывает историю. Default sort — `apply_errors` DESC, ничьи детерминированы по `subname`.

Все счётчики показываются как дельты за интервал. Накопленные итоги отдельно не дублируются. `stats_age` вычисляется как `date_trunc('seconds', now() - stats_reset)` и остаётся пустым при NULL.

| # | PG 15–17 | PG 18 | PG 19 |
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
- дельтами являются все счётчики от `apply_errors` до последнего доступного конфликта; `subname`, `subid` и `stats_age` остаются snapshot-полями.

#### Экран `recovery`

Одностроковый live-only snapshot на PG 19, все поля показываются как текущий снимок без вычисления дельт. Сырое представление возвращает не более одной строки.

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

На primary и под ролью без `pg_read_all_stats` представление возвращает ноль строк без SQL-ошибки. Экран остаётся доступным по версии и показывает пустую таблицу. При каждом входе двухсекундная статическая подпись объясняет: `Show recovery statistics (visible in recovery with pg_read_all_stats)`. Это существующее поведение подписи `archiver`/`pg_stat_io`, а не новый persistent empty-state renderer. `pg_monitor` наследует необходимое право.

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
2. legacy PG 19 с точным pre-feature списком из 15 колонок — использовать прежние заголовки и дельты только восьми существующих счётчиков, несмотря на записанную версию 19;
3. новая PG 19-раскладка из 19 колонок — использовать новые заголовки и дельты всех десяти счётчиков.

Для смешанного same-version архива смена точного списка колонок является replay boundary: первый sample новой раскладки только задаёт baseline и переустанавливает заголовки, ширины и sort state; второй sample той же раскладки даёт дельты. Работают оба направления old→new и new→old. На **каждой** границе любая запрошенная `-o` колонка разрешается заново по имени, включая сохранившуюся `stats_age`, чей индекс меняется с 14 на 18. Seed `retained,KiB` DESC применяется только если запрошенного имени в новой раскладке нет. Для проверки порядка после границы нужны минимум два samples новой раскладки.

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

- [ ] **AC-1:** На PG 14–18 `replslots` сохраняет прежние 15 колонок, порядок, запрос и дельты только восьми существующих счётчиков.
- [ ] **AC-2:** На PG 19 `replslots` показывает ровно 19 колонок в порядке из таблицы, с `mem_exceeded` и `slotsync_skips` на позициях 14/15 и `stats_age` последней.
- [ ] **AC-3:** На PG 19 дельтами являются десять счётчиков с `spill_txns` по `slotsync_skips`; обе новые числовые колонки zero-filled для physical slots, а три trailing snapshot-поля не диффуются.
- [ ] **AC-4:** `skip_age` имеет секундную точность, `skip_reason` берётся из `pg_replication_slots`; оба поля вне diff и пусты при NULL.
- [ ] **AC-5:** Default sort остаётся `retained,KiB` DESC, а standby retained WAL исполняется на реальном PG 19 standby.

### `subscription`

- [ ] **AC-6:** На PG 15–17, 18 и 19 используются соответственно 5-, 12- и 14-колоночные раскладки из таблицы; PG 14 экран не поддерживается.
- [ ] **AC-7:** Все документированные для соответствующей версии apply/sync/conflict счётчики присутствуют; на PG 19 есть `sync_seq_errors` и `update_deleted`, источник последнего — `confl_update_deleted`.
- [ ] **AC-8:** `sync_table_errors` сохраняет одно display-имя на всех версиях, хотя источник PG 15–18 называется `sync_error_count`, а PG 19 — `sync_table_error_count`.
- [ ] **AC-9:** На каждой версии дельтами являются все доступные apply/sync/conflict счётчики и только они; `stats_age` последняя, не диффуется и пуста при NULL.
- [ ] **AC-10:** Показываются все строки подписок, включая нулевые; default sort — `apply_errors` DESC с детерминированными ничьими по `subname`; штатный фильтр `/` по `subname` оставляет только совпавшие подписки.
- [ ] **AC-11:** Строки сопоставляются по `subid`, а не `subname`: после `ALTER SUBSCRIPTION ... RENAME` следующий sample сохраняет корректную identity и вычисление дельт.
- [ ] **AC-12:** Обычная роль без `pg_monitor` может выполнить запрос `subscription`; права проверены live, а не предположены по документации.

### `recovery`

- [ ] **AC-13:** На PG 19 standby с `pg_monitor` экран возвращает одну строку из 10 display-колонок в указанном порядке; ни одна колонка не диффуется.
- [ ] **AC-14:** Live standby подтверждает реальные catalog/pause значения, а deterministic PGresult/render fixtures отдельно покрывают NULL для каждого nullable LSN/TI/age и оба boolean-состояния: NULL пусто, boolean отображается `true`/`false`.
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

- [ ] **AC-23:** `subscription` и `recovery` deliberately live-only; `pgcenter record` исключает их до version filtering и печатает sorted named `not recordable (live TUI only)` INFO, не приписывая исключение неподдерживаемой версии и не пытаясь выполнить их запросы.
- [ ] **AC-24:** В tar отсутствуют entries `subscription` и `recovery`, а `replslots` продолжает записываться; новых report flags нет.
- [ ] **AC-25:** Старые архивы PG 14–18 воспроизводятся `report -L` без изменений.
- [ ] **AC-26:** Old-only pre-feature PG 19-архив с точным legacy списком 15 колонок воспроизводится с legacy layout/diff interval, без panic, out-of-range indexing или попытки вычислить новые дельты.
- [ ] **AC-27:** New-only PG 19-архив использует 19-колоночную раскладку и корректные дельты всех десяти счётчиков.
- [ ] **AC-28:** Same-version old→new и new→old архивы имеют replay boundary: первый sample новой раскладки не диффуется, второй даёт корректные дельты; заголовки, ширины и sort state соответствуют текущей раскладке.
- [ ] **AC-29:** Для mixed replay проверены `-o mem_exceeded`, `-o skip_reason` и `-o stats_age` в обоих направлениях. Появившееся имя разрешается заново, исчезнувшее возвращает seed `retained,KiB` DESC, а сохранившаяся `stats_age` продолжает сортировать по `stats_age`, а не по колонке на её прежнем индексе. После каждой границы проверяется фактический порядок минимум двух samples; stale index не используется.
- [ ] **AC-30:** `report -d -L` содержит описания четырёх новых полей и их delta/snapshot семантики.

### Standby, образ и регрессии

- [ ] **AC-31:** Тестовый образ создаёт PG 19 standby на отдельном порту, не меняет шесть существующих primary endpoints; readiness доказывает `pg_is_in_recovery()=true` и non-NULL `pg_last_wal_receive_lsn()`.
- [ ] **AC-32:** На standby физический слот с non-NULL `restart_lsn` создаётся, `replslots` с recovery-aware options исполняется и сканируется, слот удаляется в cleanup.
- [ ] **AC-33:** `OverviewReplicationLag` и `OverviewReplicationSlots` исполняются на standby с recovery-aware options; пустой aggregate допустим, SQL/scan ошибки — нет.
- [ ] **AC-34:** Отдельный CI step выполняет `go test -race -v ./internal/query -run '^(TestStandbyFixtureReady|TestPgStatRecoveryStandby|TestReplicationSlotsStandby|TestOverviewReplicationStandby)$' -count=1`. Сохранённый CI run URL/log artifact содержит `=== RUN` и `--- PASS` для каждого из четырёх имён и не содержит их `--- SKIP`; пустой filter, отсутствие FAIL или общий зелёный статус доказательством не считаются. Только после этого tech debt [006] и [010] перемещается в Resolved.
- [ ] **AC-35:** Maintainer (владелец проекта) публикует `lesovsky/pgcenter-testing:0.0.12` после отдельного подтверждения и предоставляет registry tag/digest. Публикация подтверждается registry digest, install log или `apt-cache policy` для PG 19 из stable, отсутствием beta source в образе и одинаковым tag в обоих workflows; debt [017] закрыт ссылкой на эти артефакты. Локально собранный или предполагаемый опубликованным образ не засчитывается.
- [ ] **AC-36:** CI run URL подтверждает полный зелёный gate именно на опубликованном tag/digest: race-enabled `make test` на PG 14–19, `make lint`, `make vuln`, build, существующий `testing/e2e.sh`, verbose targeted standby step и Docker build/smoke.

### Документация и известные ограничения

- [ ] **AC-37:** Обновлены built-in help, `report -d -L`, `docs/features-catalog.md`, release notes 0.12.0, roadmap 019 и project knowledge о новых экранах, раскладках, навигации и GA-образе.
- [ ] **AC-38:** Роадмап больше не описывает PG 19 GA как будущее событие; deployment/project knowledge содержит фактический новый image tag и standby endpoint.
- [ ] **AC-39:** Tech debt [029] и [035] расширены на новые server-controlled строки и поздно появляющиеся timestamp/reason значения; общий sanitizer и alignment renderer не меняются.
- [ ] **AC-40:** Ограничение проверки ненулевых live-событий явно записано: реальные subscription errors/conflicts, `mem_exceeded`, slotsync skip и promotion не индуцировались; zero/NULL fixtures не выдаются за такое покрытие.

## Ограничения

- Поддерживаемые версии — PG 14–19. `subscription` доступен начиная с PG 15, `recovery` — с PG 19; старые code paths не удаляются.
- Новые экраны deliberately live-only до retrofit в 0.13.0. Существующий `replslots` recordable и не попадает под это исключение.
- Подписки показывают только дельты: прошлый накопленный итог ошибок на экране отсутствует. Это сознательный выбор в пользу текущей активности и согласованности с `replslots`.
- `recovery` не получает нового capability probing или persistent empty-state. Пустой результат может означать primary либо отсутствие `pg_read_all_stats`.
- Ненулевые subscription errors/conflicts, memory-exceeded и slotsync-события не входят в общую приёмку; promotion не выполняется из-за разрушительности для fixture.
- Для `connect=false` subscription fixture проверяются catalog row, версии, identity и diff-семантика, а не работа publisher/subscriber workers.
- Общие debt [020] (malformed archive dimensions), [029], [035] и [037] не исправляются. Legacy handling AC-26 касается только точного валидного pre-feature PG 19 `replslots` layout и не объявляется общей валидацией архивов.
- Новых Go-зависимостей, конфигурационных параметров и миграций базы нет.
- Публикация `lesovsky/pgcenter-testing:0.0.12` maintainer-ом после отдельного подтверждения — обязательный инфраструктурный gate, а не фоновое пожелание. До предоставления registry tag/digest и CI evidence локальные SKIP не считаются полной приёмкой.

## Риски

- **Old-only PG 19 replay:** расширение diff interval без legacy handling приводит к out-of-range indexing на валидном архиве. **Митигация:** точное legacy-layout распознавание и AC-26–AC-29.
- **NULL внутри diff:** physical slots или nullable counters могут прервать весь sample. **Митигация:** `coalesce(...,0)` только для числовых diff-полей; timestamp/reason/LSN вне diff.
- **Три subscription схемы:** проверка только PG 15 и PG 19 пропустит появление конфликтов в PG 18. **Митигация:** точные ordered field tests на каждой версии PG 15–19.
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
- `subscription` и `recovery` остаются live-only; их записанный формат не замораживаем до 0.13.0.

Для tech-spec и реализации, без превращения этих идентификаторов в отдельный пользовательский контракт:

- `replslots`: PG 14–18 `(Ncols=15, DiffIntvl={6,13})`, PG 19 `(Ncols=19, DiffIntvl={6,15})`;
- `subscription`: PG 15–17 `DiffIntvl={2,3}`, PG 18 `{2,10}`, PG 19 `{2,12}`; `UniqueKey=1` (`subid`), `OrderKey=2` (`apply_errors`), DESC;
- `recovery`: `DiffIntvl={0,0}`; оба новых экрана получают `NotRecordable: true` и соответствующие `MinRequiredVersion`;
- статическая recovery-подпись использует существующий `View.Msg`, а не новый renderer.

## Тестирование

**Unit-тесты:** точные selector layouts/ordered columns/DiffIntvl/UniqueKey для PG 14–19; navigation cycle/menu/keybindings/help; synthetic diff/sort samples с ненулевыми значениями; deterministic recovery render со всеми NULL и обоими boolean; old-only/new-only/mixed replay и sort re-resolution, включая `stats_age` в обоих направлениях; recording exclusion membership/output. Тесты, защищающие legacy и version gates, должны падать при удалении соответствующей ветки, а не только проверять counts.

**Интеграционные тесты:** реальные PG 14–19 primaries; physical/logical slots; минимум две `connect=false` subscriptions с разными именами на PG 15–19, включая rename и проверку ничьих по `subname`; обычная роль для subscription; PG 19 primary/standby recovery visibility, `pg_monitor` и роль без права; pause/resume; standby physical slot и обе verbose overview queries. Standby roles, требующие CREATE/GRANT, подготавливаются на primary до base backup; на standby используется только SET/RESET ROLE.

**E2E-тесты:** существующий `testing/e2e.sh` остаётся обязательным regression gate и не объявляется покрытием новых TUI/standby путей. Для них выполняются targeted black-box сценарии и deterministic tmux-проверки на свежем `make build`. Отдельный CI step запускает четыре обязательных standby-теста с `-race -v` и непустым `-run` filter из AC-34; run URL/log сохраняется как evidence. Полный gate завершается только после публикации maintainer-ом `lesovsky/pgcenter-testing:0.0.12` и подтверждения registry digest.

## Как проверить

### Агент проверяет

| ID | AC | Тип | Дано | Делаю | Ожидаю |
|----|----|-----|------|-------|--------|
| SC-1 | AC-1–AC-5 | new | PG 14–19 primaries, physical/logical slots | Выполняю replslots selectors и два samples, сравниваю ordered fields и дельты | Прежняя раскладка до PG 18, 19 колонок на PG 19, zero-fill physical, корректные snapshot NULL и retained sort |
| SC-2 | AC-6–AC-12 | new | PG 15–19, две `connect=false` подписки с разными именами, обычная роль | Запрашиваю subscription на каждой версии, проверяю `/` по `subname`, переименовываю подписку, повторяю sample; ненулевые значения задаю только в synthetic diff/sort fixtures | Три точные раскладки, все строки и фильтрация, subid identity, apply DESC/subname tie order, корректные дельты и доступ без pg_monitor |
| SC-3 | AC-13–AC-15, AC-17 | new | PG 19 primary/standby, pg_monitor и роль без права | Сравниваю recovery на primary/standby/roles; выполняю pause/resume | Одна строка только у привилегированного standby, пустые primary/unprivileged без ошибки, paused→not paused и cleanup |
| SC-4 | AC-16, AC-18–AC-22 | new | Свежий binary, tmux, PG 14/15/18/19 | Вхожу на экраны через `o`/`O`, выбираю disabled items, открываю help | Version-aware циклы, явные suffixes, отказ без switch, один recovery caption с условиями видимости и один caption каждого экрана на путь, help совпадает с bindings |
| SC-5 | AC-23–AC-24 | new | PG 14 и PG 19, новый binary | Запускаю record на обеих версиях, проверяю stdout, unsupported count, query attempts и tar entries | На обеих версиях sorted named live-only INFO без unsupported attribution или query attempts; нет новых entries, replslots записан |
| SC-6 | AC-25–AC-30 | new/regression | Старые PG 14/19, new PG 19 и mixed old↔new synthetic archives, минимум два samples после каждой границы | Запускаю `report -L`, `-d -L`, `-o mem_exceeded`, `-o skip_reason`, `-o stats_age` в обоих направлениях | Нет panic/cross-layout delta/stale sort; `stats_age` сохраняет сортировку по имени после смены индекса, фактический порядок строк корректен, describe обновлён |
| SC-7 | AC-5, AC-31–AC-34 | new | Новый GA-based test image, PG 19 primary/standby | Запускаю verbose targeted step с четырьмя точными `-run` именами из AC-34; проверяю readiness, standby retained WAL, slot, replslots и обе overview queries | CI run URL/log содержит RUN/PASS каждого обязательного имени и нет SKIP; standby retained WAL доказан, cleanup выполнен, debt 006/010 закрыт |
| SC-8 | AC-35–AC-36 | regression | Maintainer публикует `0.0.12` и предоставляет registry tag/digest | Проверяю registry digest, stable install evidence, отсутствие beta source, workflow tags; запускаю полный gate на этом digest | Публикация доказана, CI run URL зелёный именно на опубликованном digest, прежние primary/E2E не регрессировали, debt 017 закрыт |
| SC-9 | AC-37–AC-40 | new | Финальная документация и tech-debt register | Сверяю документы с наблюдаемым поведением и сохранёнными test artifacts | Нет stale GA/version/recordability утверждений; ограничения и долги отражены честно |
| SC-10 | AC-14 | new | Deterministic recovery PGresult с NULL в каждом nullable поле и варианты `promote_triggered=true/false` | Рендерю recovery rows и сравниваю ячейки | Каждый NULL пуст, boolean всегда текст `true`/`false`; live standby не подменяет эту проверку естественным состоянием |

### Пользователь проверяет

- Как maintainer, после отдельного подтверждения опубликовать подготовленный `lesovsky/pgcenter-testing:0.0.12` и предоставить registry tag/digest для SC-8. Агент до подтверждения готовит изменения, локальные проверки и команды, но не выполняет push.
- На собственном кластере с реальной логической репликацией оценить, достаточно ли delta-only представления для рабочего разбора: накопленные итоги намеренно не показаны, а одноразовое событие видно только в своём интервале.
- На реальном synchronized standby при естественном slot-sync skip сверить `skip_reason` с PostgreSQL logs/`psql`; общая приёмка такое событие не создаёт.

## Post-implementation

Updated: 2026-11-30

Фактическое пользовательское поведение соответствует утверждённой спецификации: US-1–US-6 и
AC-1–AC-40 приняты. Все восемь автоматических сценариев `feature-r1` и ручные SC-4/SC-9 прошли;
полный quality gate на PG 14–19, включая build, race-тесты, lint, vulnerability check, E2E и
production Docker build/smoke, зелёный. Пользовательских расхождений «запланировано → реализовано»
нет.

### Added during implementation

- **Owner-approved HARNESS-001 re-freeze.** Acceptance Go/PostgreSQL clients перенесены в network
  namespace fixture-контейнера, потому что host port publishing не соединяет host loopback с
  container-loopback-only standby. Host-side record/report/tmux-пути и все product assertions
  сохранены; host networking отклонён из-за небезопасного расширения доступа к trust fixtures.
- **Test-only standby/image corrections.** На PG 19 primary включён `track_commit_timestamp`,
  необходимый существующему extended replication query после появления реального WAL receiver.
  Также исправлены ownership log directory и HBA heredoc comments для stable postgresql-common.
  Эти изменения ограничены тестовым окружением и не меняют пользовательский контракт.
- **Minimized evidence companions.** Для registry/apt/CI evidence добавлены parser-compatible
  sanitized artifacts; полные raw evidence остались вне Git. Пользовательское поведение не изменилось.

### Descoped / Deferred

- Ничего из утверждённого объёма не выброшено и не отложено как невыполненный критерий.
  `subscription` и `recovery` сознательно остаются live-TUI-only; record/report support — отдельный
  пункт roadmap 0.13.0.
- Реальные nonzero subscription errors/conflicts, `mem_exceeded`, slot-sync skips и promotion не
  индуцировались. Это явно принятые ограничения покрытия, а не deferred acceptance criteria.
  Общие ограничения [020], [029], [034] и [035] остаются открытым техдолгом.

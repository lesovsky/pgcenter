package top

import (
	"fmt"
	"testing"
	"time"

	"github.com/jroimartin/gocui"
	"github.com/lesovsky/pgcenter/internal/query"
	"github.com/lesovsky/pgcenter/internal/view"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_replslotsNextView(t *testing.T) {
	testcases := []struct {
		name    string
		current string
		version int
		want    string
	}{
		{name: "PG14 unrelated", current: "activity", version: query.PostgresV14, want: "replslots"},
		{name: "PG14 slots stays", current: "replslots", version: query.PostgresV14, want: "replslots"},
		{name: "PG14 subscription returns to slots", current: "subscription", version: query.PostgresV14, want: "replslots"},
		{name: "PG14 recovery returns to slots", current: "recovery", version: query.PostgresV14, want: "replslots"},
		{name: "PG15 unrelated", current: "activity", version: query.PostgresV15, want: "replslots"},
		{name: "PG15 slots to subscription", current: "replslots", version: query.PostgresV15, want: "subscription"},
		{name: "PG15 subscription to slots", current: "subscription", version: query.PostgresV15, want: "replslots"},
		{name: "PG15 recovery returns to slots", current: "recovery", version: query.PostgresV15, want: "replslots"},
		{name: "PG16 slots to subscription", current: "replslots", version: query.PostgresV16, want: "subscription"},
		{name: "PG16 subscription to slots", current: "subscription", version: query.PostgresV16, want: "replslots"},
		{name: "PG17 slots to subscription", current: "replslots", version: query.PostgresV17, want: "subscription"},
		{name: "PG17 subscription to slots", current: "subscription", version: query.PostgresV17, want: "replslots"},
		{name: "PG18 unrelated", current: "activity", version: query.PostgresV18, want: "replslots"},
		{name: "PG18 slots to subscription", current: "replslots", version: query.PostgresV18, want: "subscription"},
		{name: "PG18 subscription to slots", current: "subscription", version: query.PostgresV18, want: "replslots"},
		{name: "PG18 recovery returns to slots", current: "recovery", version: query.PostgresV18, want: "replslots"},
		{name: "PG19 unrelated", current: "activity", version: query.PostgresV19, want: "replslots"},
		{name: "PG19 slots to subscription", current: "replslots", version: query.PostgresV19, want: "subscription"},
		{name: "PG19 subscription to recovery", current: "subscription", version: query.PostgresV19, want: "recovery"},
		{name: "PG19 recovery to slots", current: "recovery", version: query.PostgresV19, want: "replslots"},
		{name: "above PG19 keeps recovery cycle", current: "subscription", version: 200000, want: "recovery"},
		{name: "zero version opens slots", current: "activity", version: 0, want: "replslots"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, replslotsNextView(tc.current, tc.version))
		})
	}
}

func Test_switchViewToReplicationCaption(t *testing.T) {
	testcases := []struct {
		name    string
		current string
		version int
		want    string
		message string
	}{
		{name: "PG14 slots", current: "activity", version: query.PostgresV14, want: "replslots", message: "Show replication slots statistics"},
		{name: "PG15 subscription", current: "replslots", version: query.PostgresV15, want: "subscription", message: "Show subscription statistics"},
		{name: "PG18 slots", current: "subscription", version: query.PostgresV18, want: "replslots", message: "Show replication slots statistics"},
		{name: "PG19 recovery", current: "subscription", version: query.PostgresV19, want: "recovery", message: "Show recovery statistics (visible in recovery with pg_read_all_stats)"},
		{name: "PG19 slots", current: "recovery", version: query.PostgresV19, want: "replslots", message: "Show replication slots statistics"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := &app{config: newConfig()}
			app.config.viewCh = make(chan view.View, 1)
			app.config.view = app.config.views[tc.current]
			app.postgresProps.VersionNum = tc.version
			var messages []string
			printMessage := recordCmdline(&messages)

			require.NoError(t, switchViewToWithCmdline(app, "replslots", printMessage)(nil, nil))

			select {
			case got := <-app.config.viewCh:
				assert.Equal(t, tc.want, got.Name)
			default:
				t.Fatal("successful replication hotkey path did not send a view")
			}
			assert.Empty(t, app.config.viewCh, "successful hotkey path must send exactly one view")
			assert.Equal(t, tc.want, app.config.view.Name)
			assert.Equal(t, []string{tc.message}, messages)
		})
	}
}

func Test_menuReplicationVersionLabels(t *testing.T) {
	testcases := []struct {
		version int
		want    []string
	}{
		{version: query.PostgresV14, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats — requires PostgreSQL 15",
			" pg_stat_recovery — requires PostgreSQL 19",
		}},
		{version: query.PostgresV15, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats",
			" pg_stat_recovery — requires PostgreSQL 19",
		}},
		{version: query.PostgresV16, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats",
			" pg_stat_recovery — requires PostgreSQL 19",
		}},
		{version: query.PostgresV17, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats",
			" pg_stat_recovery — requires PostgreSQL 19",
		}},
		{version: query.PostgresV18, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats",
			" pg_stat_recovery — requires PostgreSQL 19",
		}},
		{version: query.PostgresV19, want: []string{
			" pg_replication_slots / pg_stat_replication_slots",
			" pg_stat_subscription_stats",
			" pg_stat_recovery",
		}},
	}

	for _, tc := range testcases {
		t.Run(fmt.Sprintf("PG%d", tc.version/10000), func(t *testing.T) {
			got := selectMenuStyle(menuReplication, tc.version)
			assert.Equal(t, menuReplication, got.menuType)
			assert.Equal(t, tc.want, got.items)
		})
	}
}

func Test_menuSelectReplication(t *testing.T) {
	testcases := []struct {
		name        string
		version     int
		cy          int
		want        string
		wantSend    bool
		wantPaused  bool
		wantMessage string
	}{
		{name: "PG14 slots", version: query.PostgresV14, cy: 0, want: "replslots", wantSend: true, wantMessage: "Show replication slots statistics"},
		{name: "PG14 subscription disabled", version: query.PostgresV14, cy: 1, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_subscription_stats requires PostgreSQL 15"},
		{name: "PG14 recovery disabled", version: query.PostgresV14, cy: 2, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_recovery requires PostgreSQL 19"},
		{name: "PG15 subscription", version: query.PostgresV15, cy: 1, want: "subscription", wantSend: true, wantMessage: "Show subscription statistics"},
		{name: "PG15 recovery disabled", version: query.PostgresV15, cy: 2, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_recovery requires PostgreSQL 19"},
		{name: "PG16 recovery disabled", version: query.PostgresV16, cy: 2, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_recovery requires PostgreSQL 19"},
		{name: "PG17 recovery disabled", version: query.PostgresV17, cy: 2, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_recovery requires PostgreSQL 19"},
		{name: "PG18 recovery disabled", version: query.PostgresV18, cy: 2, want: "activity", wantPaused: true, wantMessage: "NOTICE: pg_stat_recovery requires PostgreSQL 19"},
		{name: "PG19 slots", version: query.PostgresV19, cy: 0, want: "replslots", wantSend: true, wantMessage: "Show replication slots statistics"},
		{name: "PG19 subscription", version: query.PostgresV19, cy: 1, want: "subscription", wantSend: true, wantMessage: "Show subscription statistics"},
		{name: "PG19 recovery", version: query.PostgresV19, cy: 2, want: "recovery", wantSend: true, wantMessage: "Show recovery statistics (visible in recovery with pg_read_all_stats)"},
		{name: "PG19 out of range uses slots", version: query.PostgresV19, cy: 5, want: "replslots", wantSend: true, wantMessage: "Show replication slots statistics"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			g := &gocui.Gui{}
			_, err := g.SetView("sysstat", 0, 0, 20, 20)
			require.Equal(t, gocui.ErrUnknownView, err)
			mv, err := g.SetView("menu", 0, 5, 72, 20)
			require.Equal(t, gocui.ErrUnknownView, err)
			require.NoError(t, mv.SetCursor(0, tc.cy))

			app := &app{config: newConfig(), ui: g}
			app.config.viewCh = make(chan view.View, 1)
			app.config.view = app.config.views["activity"]
			app.config.menu = selectMenuStyle(menuReplication, tc.version)
			app.config.paused.Store(true)
			app.postgresProps.VersionNum = tc.version
			original := app.config.view
			var messages []string

			require.NoError(t, menuSelectWithCmdline(app, recordCmdline(&messages))(g, mv))

			select {
			case got := <-app.config.viewCh:
				assert.True(t, tc.wantSend, "disabled menu item sent a view change")
				assert.Equal(t, tc.want, got.Name)
			default:
				assert.False(t, tc.wantSend, "enabled menu item did not send a view change")
			}
			assert.Empty(t, app.config.viewCh, "menu path must send at most one view")
			assert.Equal(t, tc.want, app.config.view.Name)
			if !tc.wantSend {
				assert.Equal(t, original, app.config.view)
			}
			assert.Equal(t, tc.wantPaused, app.config.paused.Load())
			assert.Equal(t, []string{tc.wantMessage}, messages)
			assert.Equal(t, menuNone, app.config.menu.menuType)
			_, err = g.View("menu")
			assert.Equal(t, gocui.ErrUnknownView, err)
		})
	}
}

func Test_keybindingsReplication(t *testing.T) {
	for _, k := range []rune{'o', 'O'} {
		t.Run("registered exactly once: "+string(k), func(t *testing.T) {
			app := newKeybindingsApp(t)

			require.NoError(t, app.ui.DeleteKeybinding("sysstat", k, gocui.ModNone))
			err := app.ui.DeleteKeybinding("sysstat", k, gocui.ModNone)
			require.Error(t, err)
			assert.Equal(t, "keybinding not found", err.Error())
		})
	}
}

func Test_keybindingsReplicationOpensMenu(t *testing.T) {
	app := &app{config: newConfig(), ui: &gocui.Gui{}}
	app.config.queryOptions.Version = query.PostgresV14

	require.NoError(t, boundHandler(t, app, "sysstat", 'O')(app.ui, nil))

	assert.Equal(t, menuReplication, app.config.menu.menuType)
	assert.Equal(t, []string{
		" pg_replication_slots / pg_stat_replication_slots",
		" pg_stat_subscription_stats — requires PostgreSQL 15",
		" pg_stat_recovery — requires PostgreSQL 19",
	}, app.config.menu.items)
	mv, err := app.ui.View("menu")
	require.NoError(t, err)
	for _, item := range app.config.menu.items {
		assert.Contains(t, mv.Buffer(), item)
	}
}

func Test_keybindingsReplicationCycles(t *testing.T) {
	app := &app{config: newConfig(), ui: &gocui.Gui{}}
	app.config.view = app.config.views["subscription"]
	app.postgresProps.VersionNum = query.PostgresV19
	received := make(chan view.View, 1)
	go func() { received <- <-app.config.viewCh }()

	require.NoError(t, boundHandler(t, app, "sysstat", 'o')(app.ui, nil))

	select {
	case got := <-received:
		assert.Equal(t, "recovery", got.Name)
	case <-time.After(time.Second):
		t.Fatal("'o' did not send the next replication view")
	}
}

func recordCmdline(messages *[]string) cmdlinePrinter {
	return func(_ *gocui.Gui, format string, args ...any) {
		*messages = append(*messages, fmt.Sprintf(format, args...))
	}
}

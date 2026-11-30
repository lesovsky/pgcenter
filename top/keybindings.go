package top

import (
	"fmt"
	"github.com/jroimartin/gocui"
	"github.com/lesovsky/pgcenter/internal/stat"
)

// Key represents binding between key button and handler should be running when user presses the button.
type key struct {
	viewname string
	key      any
	handler  func(g *gocui.Gui, v *gocui.View) error
}

// keybindings set up key bindings with handlers.
func keybindings(app *app) error {
	app.ui.InputEsc = true

	for _, k := range keybindingsList(app) {
		if err := app.ui.SetKeybinding(k.viewname, k.key, gocui.ModNone, k.handler); err != nil {
			return fmt.Errorf("setup keybindings failed: %w", err)
		}
	}

	return nil
}

// keybindingsList returns the table of key bindings. It is split out of keybindings() because a
// handler is observable only through this slice: gocui keeps its registered bindings unexported and
// offers no way to fetch or run one, so which handler a key carries could otherwise be checked by
// reading the table only. With the table returned, a test can pick a row and call its handler.
func keybindingsList(app *app) []key {
	return []key{
		{"", gocui.KeyCtrlC, app.quit()},
		{"", gocui.KeyCtrlQ, app.quit()},
		{"sysstat", 'q', app.quit()},
		{"sysstat", gocui.KeyArrowLeft, orderKeyLeft(app.config)},
		{"sysstat", gocui.KeyArrowRight, orderKeyRight(app.config)},
		{"sysstat", gocui.KeyArrowUp, increaseWidth(app.config)},
		{"sysstat", gocui.KeyArrowDown, decreaseWidth(app.config)},
		{"sysstat", '[', scrollLeft(app.config)},
		{"sysstat", ']', scrollRight(app.config)},
		{"sysstat", '<', switchSortOrder(app.config)},
		{"sysstat", ',', toggleSysTables(app.config)},
		{"sysstat", 'I', toggleIdleConns(app.config)},
		{"sysstat", 'd', switchViewTo(app, "databases")},
		{"sysstat", 'r', switchViewTo(app, "replication")},
		{"sysstat", 'o', switchViewTo(app, "replslots")},
		{"sysstat", 'O', menuOpen(menuReplication, app.config, "")},
		{"sysstat", 't', switchViewTo(app, "tables")},
		{"sysstat", 'T', menuOpen(menuTables, app.config, "")},
		{"sysstat", 'i', switchViewTo(app, "indexes")},
		{"sysstat", 's', switchViewTo(app, "sizes")},
		{"sysstat", 'f', switchViewTo(app, "functions")},
		{"sysstat", 'w', switchViewTo(app, "wal")},
		{"sysstat", 'b', switchViewTo(app, "bgwriter")},
		{"sysstat", 'p', switchViewTo(app, "progress")},
		{"sysstat", 'a', switchViewTo(app, "activity")},
		{"sysstat", 'x', switchViewTo(app, "statements")},
		{"sysstat", 'j', switchViewTo(app, "statio")},
		{"sysstat", 'Q', resetStat(app.db, app.postgresProps.ExtPGSSSchema)},
		{"sysstat", 'E', menuOpen(menuConf, app.config, "")},
		{"sysstat", 'D', menuOpen(menuDatabases, app.config, "")},
		{"sysstat", 'X', menuOpen(menuPgss, app.config, app.postgresProps.ExtPGSSSchema)},
		{"sysstat", 'P', menuOpen(menuProgress, app.config, "")},
		{"sysstat", 'J', menuOpen(menuStatIO, app.config, "")},
		{"sysstat", 'W', menuOpen(menuWAL, app.config, "")},
		{"sysstat", 'l', showPgLog(app.db, app.postgresProps.VersionNum, app.uiExit)},
		{"sysstat", 'C', showPgConfig(app.db, app.uiExit)},
		{"sysstat", '~', runPsql(app.db, app.uiExit)},
		{"sysstat", 'B', showExtra(app, stat.CollectDiskstats)},
		{"sysstat", 'N', showExtra(app, stat.CollectNetdev)},
		{"sysstat", 'F', showExtra(app, stat.CollectFsstats)},
		{"sysstat", 'L', showExtra(app, stat.CollectLogtail)},
		{"sysstat", 'v', toggleVerbose(app)},
		// gocui.KeySpace, not the rune ' ': termbox classifies bytes <= 0x20 as functional keys and
		// delivers Ch = 0, so a rune binding would register and never fire. Scoped to "sysstat" so
		// a space typed into a dialog or a menu stays a plain space.
		{"sysstat", gocui.KeySpace, togglePause(app)},
		{"sysstat", 'S', switchViewToProcPidStat(app)},
		{"sysstat", 'R', dialogOpen(app, dialogPgReload)},
		{"sysstat", '/', dialogOpen(app, dialogFilter)},
		{"sysstat", '\\', clearFilters(app.config)},
		{"sysstat", '-', dialogOpen(app, dialogCancelQuery)},
		{"sysstat", '_', dialogOpen(app, dialogTerminateBackend)},
		{"sysstat", 'n', dialogOpen(app, dialogSetMask)},
		{"sysstat", 'm', showProcMask(app.config)},
		{"sysstat", 'k', dialogOpen(app, dialogCancelGroup)},
		{"sysstat", 'K', dialogOpen(app, dialogTerminateGroup)},
		{"sysstat", 'A', dialogOpen(app, dialogChangeAge)},
		{"sysstat", 'G', dialogOpen(app, dialogQueryReport)},
		{"sysstat", 'z', dialogOpen(app, dialogChangeRefresh)},
		{"dialog", gocui.KeyEsc, dialogCancel(app)},
		{"dialog", gocui.KeyEnter, dialogFinish(app)},
		{"menu", gocui.KeyEsc, menuClose},
		{"menu", gocui.KeyArrowUp, moveCursor(moveUp, app.config)},
		{"menu", gocui.KeyArrowDown, moveCursor(moveDown, app.config)},
		{"menu", gocui.KeyEnter, menuSelect(app)},
		{"sysstat", 'h', showHelp},
		{"sysstat", gocui.KeyF1, showHelp},
		{"help", gocui.KeyEsc, closeHelp},
		{"help", 'q', closeHelp},
	}
}

package top

import (
	"fmt"
	"github.com/jroimartin/gocui"
	"github.com/lesovsky/pgcenter/internal/query"
)

// menuType defines a type of the used menu.
type menuType int

// direction defines direction of user choice in the used menu.
type direction int

const (
	// Available menu types.
	menuNone        menuType = iota // no active menu
	menuDatabases                   // menu with pg_stat_databases stats
	menuPgss                        // menu with pg_stat_statements stats
	menuProgress                    // menu with pg_stat_progress_* stats
	menuConf                        // menu with configuration files
	menuStatIO                      // menu with pg_stat_io stats
	menuWAL                         // menu with pg_stat_wal / pg_stat_archiver stats
	menuTables                      // menu with tables / autovacuum scores stats
	menuReplication                 // menu with replication slots / subscription / recovery stats

	// Directions allowed when working with menu.
	moveUp   direction = iota // move up
	moveDown                  // move down
)

// menuStyle describes menu properties.
type menuStyle struct {
	menuType          // Type of a menu
	title    string   // Title
	items    []string // List of items
}

// selectMenuStyle returns selected menuStyle properties.
func selectMenuStyle(t menuType, version int) menuStyle {
	var s menuStyle

	switch t {
	case menuDatabases:
		s = menuStyle{
			menuType: menuDatabases,
			title:    " Choose pg_stat_database mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_database general",
				" pg_stat_database sessions",
			},
		}
	case menuPgss:
		s = menuStyle{
			menuType: menuPgss,
			title:    " Choose pg_stat_statements mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_statements timings",
				" pg_stat_statements general",
				" pg_stat_statements input/output",
				" pg_stat_statements temp files input/output",
				" pg_stat_statements temp tables (local) input/output",
				" pg_stat_statements WAL usage",
				" pg_stat_statements JIT compilation",
			},
		}
	case menuProgress:
		s = menuStyle{
			menuType: menuProgress,
			title:    " Choose pg_stat_progress_* view (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_progress_vacuum",
				" pg_stat_progress_cluster",
				" pg_stat_progress_create_index",
				" pg_stat_progress_analyze",
				" pg_stat_progress_basebackup",
				" pg_stat_progress_copy",
			},
		}
	case menuConf:
		s = menuStyle{
			menuType: menuConf,
			title:    " Edit configuration file (Enter to edit, Esc to exit): ",
			items: []string{
				" postgresql.conf",
				" pg_hba.conf",
				" pg_ident.conf",
				" recovery.conf",
			},
		}
	case menuStatIO:
		s = menuStyle{
			menuType: menuStatIO,
			title:    " Choose pg_stat_io mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_io operations",
				" pg_stat_io timings",
			},
		}
	case menuWAL:
		s = menuStyle{
			menuType: menuWAL,
			title:    " Choose WAL / archiver mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_wal",
				" pg_stat_archiver",
			},
		}
	case menuTables:
		s = menuStyle{
			menuType: menuTables,
			title:    " Choose tables mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_stat_user_tables",
				" pg_stat_autovacuum_scores",
			},
		}
		if version < query.PostgresV19 {
			s.items[1] += " — requires PostgreSQL 19"
		}
	case menuReplication:
		s = menuStyle{
			menuType: menuReplication,
			title:    " Choose replication statistics mode (Enter to choose, Esc to exit): ",
			items: []string{
				" pg_replication_slots / pg_stat_replication_slots",
				" pg_stat_subscription_stats",
				" pg_stat_recovery",
			},
		}
		if version < query.PostgresV15 {
			s.items[1] += " — requires PostgreSQL 15"
		}
		if version < query.PostgresV19 {
			s.items[2] += " — requires PostgreSQL 19"
		}
	default:
		s = menuStyle{
			menuType: menuNone,
		}
	}

	return s
}

// menuOpen selects menu requested menu properties and opens UI view object for menu.
func menuOpen(m menuType, config *config, pgssSchema string) func(g *gocui.Gui, _ *gocui.View) error {
	return func(g *gocui.Gui, _ *gocui.View) error {
		s := selectMenuStyle(m, config.queryOptions.Version)

		// in case of opening menu for switching to pg_stat_statements and if it isn't available - it's unnecessary to open menu, just notify user and do nothing
		if pgssSchema == "" && s.menuType == menuPgss {
			printCmdline(g, "NOTICE: pg_stat_statements not found")
			return nil
		}

		v, err := g.SetView("menu", 0, 5, 72, 6+len(s.items))
		if err != nil {
			if err != gocui.ErrUnknownView {
				return err
			}
			v.Title = s.title
		}
		if _, err := g.SetCurrentView("menu"); err != nil {
			return err
		}

		err = menuDraw(v, s.items)
		if err != nil {
			return err
		}

		// Save menu properties in config.
		config.menu = s

		return nil
	}
}

// menuSelect run appropriate handler depending on user choice.
func menuSelect(app *app) func(g *gocui.Gui, v *gocui.View) error {
	return menuSelectWithCmdline(app, printCmdline)
}

func menuSelectWithCmdline(app *app, printMessage cmdlinePrinter) func(g *gocui.Gui, v *gocui.View) error {
	return func(g *gocui.Gui, v *gocui.View) error {
		// 'cy' points to an index of the selected menu item, use it to switch to a context.
		_, cy := v.Cursor()

		switch app.config.menu.menuType {
		case menuDatabases:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "databases_general")
			case 1:
				viewSwitchHandler(app.config, "databases_sessions")
			default:
				viewSwitchHandler(app.config, "databases_general")
			}
			printMessage(app.ui, "%s", app.config.view.Msg)
		case menuPgss:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "statements_timings")
			case 1:
				viewSwitchHandler(app.config, "statements_general")
			case 2:
				viewSwitchHandler(app.config, "statements_io")
			case 3:
				viewSwitchHandler(app.config, "statements_temp")
			case 4:
				viewSwitchHandler(app.config, "statements_local")
			case 5:
				viewSwitchHandler(app.config, "statements_wal")
			case 6:
				viewSwitchHandler(app.config, "statements_jit")
			default:
				viewSwitchHandler(app.config, "statements_timings")
			}
			printMessage(app.ui, "%s", app.config.view.Msg)
		case menuProgress:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "progress_vacuum")
			case 1:
				viewSwitchHandler(app.config, "progress_cluster")
			case 2:
				viewSwitchHandler(app.config, "progress_index")
			case 3:
				viewSwitchHandler(app.config, "progress_analyze")
			case 4:
				viewSwitchHandler(app.config, "progress_basebackup")
			case 5:
				viewSwitchHandler(app.config, "progress_copy")
			default:
				viewSwitchHandler(app.config, "progress_vacuum")
			}
			printMessage(app.ui, "%s", app.config.view.Msg)
		case menuStatIO:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "stat_io")
			case 1:
				viewSwitchHandler(app.config, "stat_io_time")
			default:
				viewSwitchHandler(app.config, "stat_io")
			}
			printMessage(app.ui, "%s", app.config.view.Msg)
		case menuWAL:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "wal")
			case 1:
				viewSwitchHandler(app.config, "archiver")
			default:
				viewSwitchHandler(app.config, "wal")
			}
			printMessage(app.ui, "%s", app.config.view.Msg)
		case menuTables:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "tables")
				printMessage(app.ui, "%s", app.config.view.Msg)
			case 1:
				if app.postgresProps.VersionNum >= query.PostgresV19 {
					viewSwitchHandler(app.config, "autovacuum_scores")
					printMessage(app.ui, "%s", app.config.view.Msg)
				} else {
					printMessage(app.ui, "NOTICE: pg_stat_autovacuum_scores requires PostgreSQL 19")
				}
			default:
				viewSwitchHandler(app.config, "tables")
				printMessage(app.ui, "%s", app.config.view.Msg)
			}
		case menuReplication:
			switch cy {
			case 0:
				viewSwitchHandler(app.config, "replslots")
				printMessage(app.ui, "%s", app.config.view.Msg)
			case 1:
				if app.postgresProps.VersionNum >= query.PostgresV15 {
					viewSwitchHandler(app.config, "subscription")
					printMessage(app.ui, "%s", app.config.view.Msg)
				} else {
					printMessage(app.ui, "NOTICE: pg_stat_subscription_stats requires PostgreSQL 15")
				}
			case 2:
				if app.postgresProps.VersionNum >= query.PostgresV19 {
					viewSwitchHandler(app.config, "recovery")
					printMessage(app.ui, "%s", app.config.view.Msg)
				} else {
					printMessage(app.ui, "NOTICE: pg_stat_recovery requires PostgreSQL 19")
				}
			default:
				viewSwitchHandler(app.config, "replslots")
				printMessage(app.ui, "%s", app.config.view.Msg)
			}
		case menuConf:
			switch cy {
			case 0:
				if err := editPgConfig(g, app.db, gucMainConfFile, app.uiExit); err != nil {
					return err
				}
			case 1:
				if err := editPgConfig(g, app.db, gucHbaFile, app.uiExit); err != nil {
					return err
				}
			case 2:
				if err := editPgConfig(g, app.db, gucIdentFile, app.uiExit); err != nil {
					return err
				}
			case 3:
				if err := editPgConfig(g, app.db, gucRecoveryFile, app.uiExit); err != nil {
					return err
				}
			}
		case menuNone:
			/* do nothing */
		}

		// When menu item has been submitted by user, close menu and reset menu properties in the config.
		app.config.menu = selectMenuStyle(menuNone, 0)
		return menuClose(g, v)
	}
}

// menuClose destroys UI view object and return focus to 'sysstat' view.
func menuClose(g *gocui.Gui, _ *gocui.View) error {
	if err := g.DeleteView("menu"); err != nil {
		return err
	}

	if _, err := g.SetCurrentView("sysstat"); err != nil {
		return err
	}
	return nil
}

// menuDraw draws passed items in the menu.
func menuDraw(v *gocui.View, items []string) error {
	_, cy := v.Cursor()
	v.Clear()
	// print menu items
	for i, item := range items {
		if i == cy {
			_, err := fmt.Fprintln(v, "\033[30;47m"+item+"\033[0m")
			if err != nil {
				return err
			}
		} else {
			_, err := fmt.Fprintln(v, item)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// moveCursor handles user input in the menu.
func moveCursor(d direction, config *config) func(g *gocui.Gui, v *gocui.View) error {
	return func(_ *gocui.Gui, v *gocui.View) error {
		if v == nil {
			return nil
		}

		limit := len(config.menu.items)

		cx, cy := v.Cursor()
		switch d {
		case moveDown:
			// Set cursor position to next menu item, check if it's out of last menu item then set cursor to the first menu item.
			pos := cy + 1
			if pos >= limit {
				pos = 0
			}

			err := v.SetCursor(cx, pos)
			if err != nil {
				return err
			}
			err = menuDraw(v, config.menu.items)
			if err != nil {
				return err
			}
		case moveUp:
			// Set cursor position to prior item, check if it's out of first menu item then set cursor to the last menu item.
			pos := cy - 1
			if pos < 0 {
				pos = limit - 1
			}

			err := v.SetCursor(cx, pos)
			if err != nil {
				return err
			}
			err = menuDraw(v, config.menu.items)
			if err != nil {
				return err
			}
		}

		return nil
	}
}

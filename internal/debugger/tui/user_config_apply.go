package tui

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/config"
)

// This file is where the TUI takes what the configuration file says (spec 14.1): the entry point that NewApp
// uses and that a command checks the file with before it touches the terminal (CheckUserConfig), what is
// wrong with the file, and the layout. The keys are in user_config_keys.go and the colors in
// user_config_theme.go.
//
// Package config has checked what it can without the TUI: the shape of the file, the groups, the panes, the
// layouts and the roles that it names, and the colors. What only the TUI knows is checked here, in the same
// form and at the same places of the file: that an action exists, that a key is one, and that the key map the
// file makes has no conflict.

// CheckUserConfig checks what the TUI would make of the configuration file cfg, as config.Load read it, and
// keeps nothing of it: the actions that the keys section names, its key sequences, and the key map that it makes
// with the default one (KeyMap.Validate). It returns nil if nothing is wrong (and if cfg is nil), the error if
// one thing is, and the errors joined (errors.Join) if more are, in the order of the file. Each is a
// *config.Error at the value that is wrong, as those of config.Load are (keys[2].action, keys[0].keys[1]),
// and all that can be found is listed, not only the first.
//
// NewApp makes the same check, and refuses a Config.UserConfig that fails it. A command that takes the file
// calls this right after it has read it, whatever front end it is going to run: a file that the TUI would
// refuse is refused in line mode too, and before the terminal is touched.
func CheckUserConfig(cfg *config.Config) error {
	_, err := withUserConfig(Config{UserConfig: cfg})
	return err
}

// withUserConfig returns cfg with the KeyMap, the Theme, the Layout and the InlineValues that its UserConfig
// makes: the key map is that of cfg.KeyMap (the default one if nil) with the entries of the keys section
// applied, the theme is the default one with the colors laid over it, the layout is the one of the file if cfg
// has none, and the inline values are on if the file says so (they stay on if cfg has them on). What the file
// does not say is left as it is, and so is cfg if it has no UserConfig.
func withUserConfig(cfg Config) (Config, error) {
	user := cfg.UserConfig
	if user == nil {
		return cfg, nil
	}
	if cfg.Theme != nil && len(user.Colors) > 0 {
		return cfg, errors.New("tui: Config.Theme is set, and so are the colors of Config.UserConfig, which are laid over the default theme: give one of them")
	}

	var probs userProblems
	if len(user.Keys) > 0 {
		base := DefaultBindings()
		if cfg.KeyMap != nil {
			base = cfg.KeyMap.Bindings()
		}
		km, err := userKeyMap(base, user.Keys, &probs)
		if err != nil {
			return cfg, err
		}
		cfg.KeyMap = km
	}
	if len(user.Colors) > 0 {
		cfg.Theme = userTheme(user.Colors, &probs)
	}
	layout := userLayout(user.Layout, &probs)
	if cfg.Layout == "" {
		cfg.Layout = layout
	}
	if user.InlineValues {
		cfg.InlineValues = true
	}

	return cfg, probs.Err()
}

// userLayout returns the layout that the file starts the TUI with, which is empty if it says none.
// Package config has checked the name against its own list of layouts: this is the check against the
// layouts that exist.
func userLayout(l config.Layout, probs *userProblems) string {
	if l.Name == "" {
		return ""
	}
	if !slices.Contains(LayoutNames(), l.Name) {
		probs.Add(l.Pos, "unknown layout %q (the layouts are %s)", l.Name, strings.Join(LayoutNames(), ", "))
		return ""
	}
	return l.Name
}

// userProblems collects what is wrong with the file, so that all of it is reported and not only the
// first.
type userProblems struct {
	list []userProblem
}

// userProblem is a mistake, and the line of the file that it is on, which orders the list.
type userProblem struct {
	Line int
	Err  error
}

// Add records a mistake at pos: the message is the one that Pos.Errorf makes of format and args.
func (p *userProblems) Add(pos config.Pos, format string, args ...any) {
	p.list = append(p.list, userProblem{Line: pos.Line, Err: pos.Errorf(format, args...)})
}

// Err returns nil if nothing was recorded, the error if one thing was, and the errors joined, in the
// order of the file, if more were: as config.Parse does.
func (p *userProblems) Err() error {
	if len(p.list) == 1 {
		return p.list[0].Err
	}
	slices.SortStableFunc(p.list, func(a, b userProblem) int { return cmp.Compare(a.Line, b.Line) })
	errs := make([]error, len(p.list))
	for i, pr := range p.list {
		errs[i] = pr.Err
	}
	return errors.Join(errs...)
}

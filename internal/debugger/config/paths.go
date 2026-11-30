package config

import (
	"os"
	"path/filepath"
)

// The names of the directory and of the files, under the directories that the XDG variables name
// (spec 14.1).
const (
	dirName         = "bag3l"
	configFileName  = "debugger.yaml"
	historyFileName = "debug_history"
)

// ConfigPath returns where the configuration file is: $XDG_CONFIG_HOME/bag3l/debugger.yaml,
// or ~/.config/bag3l/debugger.yaml when the variable is not set, is empty, or is not an
// absolute path (which the XDG specification says to ignore). It is empty if there is no home
// directory to look in, and then there is no file.
func ConfigPath() string {
	return userFile("XDG_CONFIG_HOME", []string{".config"}, configFileName)
}

// HistoryPath returns where the history file is: $XDG_STATE_HOME/bag3l/debug_history, or
// ~/.local/state/bag3l/debug_history when the variable is not set, is empty, or is not an
// absolute path. It is empty if there is no home directory to look in, and then the history is
// not kept between runs.
func HistoryPath() string {
	return userFile("XDG_STATE_HOME", []string{".local", "state"}, historyFileName)
}

// userFile returns the path of a file of the debugger under the directory that the variable
// names, or under the directory of the home that fallback leads to.
func userFile(variable string, fallback []string, name string) string {
	dir := os.Getenv(variable)
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		dir = filepath.Join(append([]string{home}, fallback...)...)
	}
	return filepath.Join(dir, dirName, name)
}

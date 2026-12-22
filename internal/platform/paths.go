// Package platform provides platform-specific functionality
package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

// Folder and file names. The legacy ones are what earlier versions used;
// internal/storagemove renames them and leaves links behind.
const (
	appName            = "postilaatikko"
	legacyAppName      = "aerion"
	appTitle           = "Postilaatikko"
	legacyAppTitle     = "Aerion"
	databaseName       = "postilaatikko.db"
	legacyDatabaseName = "aerion.db"
)

// DatabaseFile is the main mail database inside dataDir. Every process (app,
// helper, tools) names the file through this. A folder that still has the
// database under its legacy name keeps using it until it is renamed.
func DatabaseFile(dataDir string) string {
	if _, err := os.Stat(NewDatabaseFile(dataDir)); err == nil {
		return NewDatabaseFile(dataDir)
	}
	if _, err := os.Stat(LegacyDatabaseFile(dataDir)); err == nil {
		return LegacyDatabaseFile(dataDir)
	}
	return NewDatabaseFile(dataDir)
}

// NewDatabaseFile is the database's current name inside dataDir.
func NewDatabaseFile(dataDir string) string { return filepath.Join(dataDir, databaseName) }

// LegacyDatabaseFile is the name earlier versions gave the database.
func LegacyDatabaseFile(dataDir string) string { return filepath.Join(dataDir, legacyDatabaseName) }

// StorageFolder is one of the app's folders under its legacy and current name.
type StorageFolder struct {
	Old, New string
	Data     bool // holds the mail database
}

// ResolveFolder is the folder to use now: the current name, unless only the
// legacy folder holds an installation.
func ResolveFolder(f StorageFolder) string {
	if f.inUse() {
		return f.New
	}
	if info, err := os.Stat(f.Old); err == nil && info.IsDir() {
		return f.Old
	}
	return f.New
}

// inUse reports whether the folder under its current name is this app's. A
// data folder must hold a database: another program may use the same name.
func (f StorageFolder) inUse() bool {
	if !f.Data {
		entries, err := os.ReadDir(f.New)
		return err == nil && len(entries) > 0
	}
	for _, name := range []string{"device.db", databaseName, legacyDatabaseName} {
		if _, err := os.Stat(filepath.Join(f.New, name)); err == nil {
			return true
		}
	}
	return false
}

func storageFolder(parent, legacy, current string, data bool) StorageFolder {
	return StorageFolder{Old: filepath.Join(parent, legacy), New: filepath.Join(parent, current), Data: data}
}

// DefaultDataDir is the data folder used when no other is given.
func DefaultDataDir() (string, error) {
	paths, err := GetPaths()
	if err != nil {
		return "", err
	}
	return paths.Data, nil
}

// Paths holds the application data paths
type Paths struct {
	Config string // Configuration files (config.toml, accounts/)
	Data   string // Persistent data (databases, keys, attachments)
	Cache  string // Cached data (can be deleted)

	folders []StorageFolder
}

func pathsFrom(config, data, cache StorageFolder) *Paths {
	folders := []StorageFolder{data}
	for _, f := range []StorageFolder{config, cache} {
		if f.Old != data.Old {
			folders = append(folders, f)
		}
	}
	return &Paths{Config: ResolveFolder(config), Data: ResolveFolder(data), Cache: ResolveFolder(cache), folders: folders}
}

// StorageFolders lists the app's folders for internal/storagemove.
func (p *Paths) StorageFolders() []StorageFolder { return p.folders }

// GetPaths returns platform-specific paths for the application
func GetPaths() (*Paths, error) {
	switch runtime.GOOS {
	case "linux":
		return getLinuxPaths()
	case "darwin":
		return getDarwinPaths()
	case "windows":
		return getWindowsPaths()
	default:
		// Fallback to Linux-style paths
		return getLinuxPaths()
	}
}

// getLinuxPaths returns XDG-compliant paths for Linux
func getLinuxPaths() (*Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	// XDG Base Directory Specification
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}

	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" {
		cacheHome = filepath.Join(home, ".cache")
	}

	return pathsFrom(
		storageFolder(configHome, legacyAppName, appName, false),
		storageFolder(dataHome, legacyAppName, appName, true),
		storageFolder(cacheHome, legacyAppName, appName, false),
	), nil
}

// getDarwinPaths returns macOS-style paths
func getDarwinPaths() (*Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	appSupport := storageFolder(filepath.Join(home, "Library", "Application Support"), legacyAppTitle, appTitle, true)
	caches := storageFolder(filepath.Join(home, "Library", "Caches"), legacyAppTitle, appTitle, false)
	return pathsFrom(appSupport, appSupport, caches), nil
}

// getWindowsPaths returns Windows-style paths
func getWindowsPaths() (*Paths, error) {
	// APPDATA is for roaming data (synced across machines)
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		appData = filepath.Join(home, "AppData", "Roaming")
	}

	// LOCALAPPDATA is for local data (not synced)
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		localAppData = filepath.Join(home, "AppData", "Local")
	}

	roaming := storageFolder(appData, legacyAppTitle, appTitle, true)
	paths := pathsFrom(roaming, roaming, storageFolder(localAppData, legacyAppTitle, appTitle, false))
	paths.Cache = filepath.Join(paths.Cache, "Cache")
	return paths, nil
}

// IsFlatpak returns true if the application is running inside a Flatpak sandbox.
func IsFlatpak() bool {
	return os.Getenv("FLATPAK_ID") != ""
}

// EnsureDirectories creates all necessary directories if they don't exist
func (p *Paths) EnsureDirectories() error {
	dirs := []string{
		p.Config,
		filepath.Join(p.Config, "accounts"),
		p.Data,
		filepath.Join(p.Data, "search"),
		filepath.Join(p.Data, "attachments"),
		filepath.Join(p.Data, "keys"),
		filepath.Join(p.Data, "extensions"),
		p.Cache,
		filepath.Join(p.Cache, "avatars"),
		filepath.Join(p.Cache, "bodies"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}

	return nil
}

// DatabasePath returns the path to the main database
func (p *Paths) DatabasePath() string {
	return DatabaseFile(p.Data)
}

// DeviceDatabasePath returns the path to the desktop-owned state database.
func (p *Paths) DeviceDatabasePath() string {
	return filepath.Join(p.Data, "device.db")
}

// ContactsDatabasePath returns the path to the contacts database
func (p *Paths) ContactsDatabasePath() string {
	return filepath.Join(p.Data, "contacts.db")
}

// SearchIndexPath returns the path to the search index directory for an account
func (p *Paths) SearchIndexPath(accountID string) string {
	return filepath.Join(p.Data, "search", accountID)
}

// KeyringPath returns the path to the PGP keyring directory
func (p *Paths) KeyringPath() string {
	return filepath.Join(p.Data, "keys")
}

// ConfigFilePath returns the path to the main config file
func (p *Paths) ConfigFilePath() string {
	return filepath.Join(p.Config, "config.toml")
}

// AttachmentsPath returns the path to the attachments directory
func (p *Paths) AttachmentsPath() string {
	return filepath.Join(p.Data, "attachments")
}

// ExtensionsDir returns the root directory containing per-extension SQLite
// databases at <ExtensionsDir>/<name>/data.db. Each extension owns its own
// subdirectory; cross-extension data access goes through the v1 Core API.
func (p *Paths) ExtensionsDir() string {
	return filepath.Join(p.Data, "extensions")
}

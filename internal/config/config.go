package config

import (
	"bytes"
	"fmt"
	"github.com/SyncYomi/SyncYomi/internal/api"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"text/template"
)

var configTemplate = `# config.toml

# Hostname / IP
#
# Default: "localhost"
#
host = "{{ .host }}"

# Port
#
# Default: 8282
#
port = 8282

# Database Type
# Set database type to use. Supported: sqlite, postgres
# If not defined, sqlite will be used by default.
# Make sure postgres is installed and running before using it.
#
# Optional
#
#DatabaseType = "sqlite"

# Postgres Host
# Set postgres host to use.
#
# Optional
#
#PostgresHost = "localhost"

# Postgres Port
# Set postgres port to use.
#
# Optional
#
#PostgresPort = "5434"

# Postgres Database
# Set postgres database to use. Default: syncyomi (use this with the included docker-compose).
# Use "postgres" only if your Postgres user has CREATE on schema public (e.g. pre-15 or custom grants).
#
# Optional
#
#PostgresDatabase = "syncyomi"

# Postgres User
# Set postgres user to use.
#
#PostgresUser = "SyncYomi"

# Postgres Pass
# Set postgres password to use.
#
#
#PostgresPass = "SyncYomi"

# Postgres SSL Mode
# Set which SSL mode to communicate with Postgres. 
# Options: disable, allow, prefer, require, verify-ca, verify-full
# View impact of each option in official Postgres documentation: https://www.postgresql.org/docs/current/libpq-ssl.html#LIBPQ-SSL-SSLMODE-STATEMENTS
#PostgresSslMode = "disable"

# Base url
# Set custom baseUrl eg /SyncYomi/ to serve in subdirectory.
# Not needed for subdomain, or by accessing with the :port directly.
#
# Optional
#
#baseUrl = "/SyncYomi/"

# tachiyomi-sync-server logs file
# If not defined, logs to stdout make sure it's forward slash otherwise it won't work
#
# Optional
#
#logPath = "log/SyncYomi.log"

# Log level
#
# Default: "DEBUG"
#
# Options: "ERROR", "DEBUG", "INFO", "WARN", "TRACE"
#
logLevel = "DEBUG"

# Log Max Size
#
# Default: 50
#
# Max log size in megabytes
#
#logMaxSize = 50

# Log Max Backups
#
# Default: 3
#
# Max amount of old log files
#
#logMaxBackups = 3

# Check for updates
#
checkForUpdates = true

# Sync payload size limit
#
# Default: 64
#
# Largest sync payload (in megabytes) accepted from a client on
# PUT /api/sync/content. Larger uploads are rejected with 413.
# Set to 0 to disable the limit.
#
#syncMaxBodySizeMB = 64

# Sync history
#
# Default: 10
#
# Number of previous sync payloads kept per API key so a bad sync can be
# rolled back from the web UI. Each entry stores a full payload.
# Set to 0 to disable.
#
#syncHistoryLimit = 10

# Session secret
#
# Signs the web UI session cookie. Generated on first start; a missing or
# placeholder value is replaced and written here on the next start.
#
sessionSecret = "{{ .sessionSecret }}"

# Secure cookie
#
# Default: false
#
# Marks the session cookie as Secure. Browsers reject Secure cookies over plain
# HTTP, so only enable this when SyncYomi is reached over HTTPS. It is detected
# automatically from X-Forwarded-Proto; set this when your reverse proxy
# terminates TLS but does not send that header.
#
#secureCookie = false

# Cross-origin browser access
#
# Default: [] (none)
#
# Web pages served from another origin can always read public responses, but
# only the origins listed here may also send the web UI session cookie. This
# matters for pages on the same site but another origin (another port or a
# subdomain); the session cookie is never sent from other sites. Each entry is
# scheme://host[:port] without a path, for example ["https://sync.example.com"].
# Sync clients are not browsers and need nothing.
#
#corsAllowedOrigins = []

# Passkeys
#
# Default: off
#
# Set webauthnOrigin to the exact address people use to open SyncYomi to allow
# signing in with passkeys, for example "https://sync.example.com". It must be a
# domain name served over https (plain http only works for localhost) and
# passkeys only work through this address: if the domain changes, passkeys have
# to be added again. webauthnRpName is the name shown by the browser prompt.
#
#webauthnOrigin = ""
#webauthnRpName = "SyncYomi"

# Public URL
#
# Default: "" (no links)
#
# Set publicUrl to the address people use to open SyncYomi, for example
# "https://sync.example.com", to add a link back to the web UI to
# notifications. It must start with http:// or https://. The baseUrl above is
# added to it when it is not already part of the address.
#
#publicUrl = ""
`

func writeConfig(configPath string, configFile string) error {
	cfgPath := filepath.Join(configPath, configFile)

	// check if configPath exists, if not create it
	if _, err := os.Stat(configPath); errors.Is(err, os.ErrNotExist) {
		err := os.MkdirAll(configPath, os.ModePerm)
		if err != nil {
			log.Println(err)
			return err
		}
	}

	// check if config exists, if not create it
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		// set default host
		host := "127.0.0.1"

		if _, err := os.Stat("/.dockerenv"); err == nil {
			// docker creates a .dockerenv file at the root
			// of the directory tree inside the container.
			// if this file exists then the viewer is running
			// from inside a container so return true
			host = "0.0.0.0"
		} else if pd, _ := os.Open("/proc/1/cgroup"); pd != nil {
			defer func(pd *os.File) {
				err := pd.Close()
				if err != nil {
					log.Printf("error closing proc/cgroup: %q", err)
				}
			}(pd)
			b := make([]byte, 4096, 4096)
			_, err := pd.Read(b)
			if err != nil {
				return err
			}
			if strings.Contains(string(b), "/docker") || strings.Contains(string(b), "/lxc") {
				host = "0.0.0.0"
			}
		}

		f, err := os.Create(cfgPath)
		if err != nil { // perm 0666
			// handle failed create
			log.Printf("error creating file: %q", err)
			return err
		}
		defer func(f *os.File) {
			err := f.Close()
			if err != nil {
				log.Printf("error closing file: %q", err)
			}
		}(f)

		// generate default sessionSecret
		sessionSecret := api.GenerateSecureToken(sessionSecretBytes)

		// setup text template to inject variables into
		tmpl, err := template.New("config").Parse(configTemplate)
		if err != nil {
			return errors.Wrap(err, "could not create config template")
		}

		tmplVars := map[string]string{
			"host":          host,
			"sessionSecret": sessionSecret,
		}

		var buffer bytes.Buffer
		if err = tmpl.Execute(&buffer, &tmplVars); err != nil {
			return errors.Wrap(err, "could not write torrent url template output")
		}

		if _, err = f.WriteString(buffer.String()); err != nil {
			log.Printf("error writing contents to file: %v %q", configPath, err)
			return err
		}

		return f.Sync()
	}

	return nil
}

type Config interface {
	UpdateConfig() error
	DynamicReload(log logger.Logger)
}

type AppConfig struct {
	Config            *domain.Config
	WebauthnOriginErr error
	PublicURLErr      error
	m                 sync.Mutex
}

func New(configPath string, version string) *AppConfig {
	c := &AppConfig{}
	c.defaults()
	c.Config.Version = version
	c.Config.ConfigPath = configPath

	c.load(configPath)

	return c
}

func (c *AppConfig) defaults() {
	c.Config = &domain.Config{
		Version:          "dev",
		Host:             "localhost",
		Port:             8282,
		LogLevel:         "TRACE",
		LogPath:          "",
		LogMaxSize:       50,
		LogMaxBackups:    3,
		BaseURL:          "/",
		SessionSecret:    "",
		SecureCookie:     false,
		CheckForUpdates:  true,
		DatabaseType:     "sqlite",
		PostgresHost:     "localhost",
		PostgresPort:     5434,
		PostgresDatabase: "syncyomi",
		PostgresUser:     "SyncYomi",
		PostgresPass:     "SyncYomi",
		PostgresSslMode:  "disable",

		SyncMaxBodySizeMB: 64,
		SyncHistoryLimit:  10,

		WebauthnRpName: defaultWebauthnRpName,
	}
}

func (c *AppConfig) load(configPath string) {
	viper.SetConfigType("toml")

	configPath = path.Clean(configPath)

	if configPath != "" {
		if err := writeConfig(configPath, "config.toml"); err != nil {
			log.Printf("write error: %q", err)
		}

		viper.SetConfigFile(path.Join(configPath, "config.toml"))
	} else {
		viper.SetConfigName("config")

		viper.AddConfigPath(".")
		viper.AddConfigPath("$HOME/.config/syncyomi")
		viper.AddConfigPath("$HOME/.syncyomi")
	}

	if err := viper.ReadInConfig(); err != nil {
		log.Printf("config read error: %q", err)
	}

	if err := viper.Unmarshal(&c.Config); err != nil {
		log.Fatalf("Could not unmarshal config file: %v", viper.ConfigFileUsed())
	}

	origin, err := normalizeWebauthnOrigin(c.Config.WebauthnOrigin)
	c.Config.WebauthnOrigin = origin
	if err != nil {
		c.WebauthnOriginErr = fmt.Errorf("%s: %w", viper.ConfigFileUsed(), err)
	}
	if strings.TrimSpace(c.Config.WebauthnRpName) == "" {
		c.Config.WebauthnRpName = defaultWebauthnRpName
	}

	publicURL, err := normalizePublicURL(c.Config.PublicURL)
	c.Config.PublicURL = publicURL
	if err != nil {
		c.PublicURLErr = fmt.Errorf("%s: %w", viper.ConfigFileUsed(), err)
	}

	origins, err := NormalizeOrigins(c.Config.CorsAllowedOrigins)
	if err != nil {
		log.Fatalf("Invalid configuration in %v: %v", viper.ConfigFileUsed(), err)
	}
	c.Config.CorsAllowedOrigins = origins

	if c.ensureSessionSecret() {
		c.persistGeneratedSessionSecret()
	}
}

const (
	defaultWebauthnRpName = "SyncYomi"
	legacySessionSecret   = "secret-session-key"
	sessionSecretBytes    = 32
)

func (c *AppConfig) ensureSessionSecret() bool {
	if c.Config.SessionSecret != "" && c.Config.SessionSecret != legacySessionSecret {
		return false
	}
	c.Config.SessionSecret = api.GenerateSecureToken(sessionSecretBytes)
	return true
}

func (c *AppConfig) persistGeneratedSessionSecret() {
	file := c.configFile()
	if err := c.UpdateConfig(); err != nil {
		log.Printf("sessionSecret was missing or the placeholder in %s and could not be saved (%v); using a one-off secret, web sessions will not survive a restart", file, err)
		return
	}
	log.Printf("sessionSecret was missing or the placeholder in %s; generated a new one and saved it", file)
}

func (c *AppConfig) DynamicReload(log logger.Logger) {
	viper.OnConfigChange(func(e fsnotify.Event) {
		c.m.Lock()

		logLevel := viper.GetString("logLevel")
		c.Config.LogLevel = logLevel
		log.SetLogLevel(c.Config.LogLevel)

		logPath := viper.GetString("logPath")
		c.Config.LogPath = logPath

		checkUpdates := viper.GetBool("checkForUpdates")
		c.Config.CheckForUpdates = checkUpdates

		log.Debug().Msg("config file reloaded!")

		c.m.Unlock()
	})
	viper.WatchConfig()

	return
}

func (c *AppConfig) configFile() string {
	if used := viper.ConfigFileUsed(); used != "" {
		return used
	}
	return path.Join(c.Config.ConfigPath, "config.toml")
}

func (c *AppConfig) UpdateConfig() error {
	file := c.configFile()

	f, err := os.ReadFile(file)
	if err != nil {
		return errors.Wrap(err, "could not read config file: %s", file)
	}

	lines := strings.Split(string(f), "\n")
	lines = c.processLines(lines)

	output := strings.Join(lines, "\n")
	if err := os.WriteFile(file, []byte(output), 0644); err != nil {
		return errors.Wrap(err, "could not write config file: %s", file)
	}

	return nil
}

var sessionSecretLine = regexp.MustCompile(`^\s*#?\s*sessionSecret\s*=`)

func (c *AppConfig) processLines(lines []string) []string {
	var (
		foundLineUpdate        = false
		foundLineLogLevel      = false
		foundLineLogPath       = false
		foundLineSessionSecret = c.Config.SessionSecret == ""
	)
	sessionSecretOutput := "sessionSecret = " + strconv.Quote(c.Config.SessionSecret)

	for i, line := range lines {
		if !foundLineSessionSecret && sessionSecretLine.MatchString(line) {
			lines[i] = sessionSecretOutput
			foundLineSessionSecret = true
		}
		if !foundLineUpdate && strings.Contains(line, "checkForUpdates =") {
			lines[i] = fmt.Sprintf("checkForUpdates = %t", c.Config.CheckForUpdates)
			foundLineUpdate = true
		}
		if !foundLineLogLevel && strings.Contains(line, "logLevel =") {
			lines[i] = fmt.Sprintf(`logLevel = "%s"`, c.Config.LogLevel)
			foundLineLogLevel = true
		}
		if !foundLineLogPath && strings.Contains(line, "logPath =") {
			if c.Config.LogPath == "" {
				lines[i] = `#logPath = ""`
			} else {
				lines[i] = fmt.Sprintf("logPath = \"%s\"", c.Config.LogPath)
			}
			foundLineLogPath = true
		}
	}

	if !foundLineUpdate {
		lines = append(lines, "# Check for updates")
		lines = append(lines, "#")
		lines = append(lines, fmt.Sprintf("checkForUpdates = %t", c.Config.CheckForUpdates))
	}

	if !foundLineLogLevel {
		lines = append(lines, "# Log level")
		lines = append(lines, "#")
		lines = append(lines, `# Default: "DEBUG"`)
		lines = append(lines, "#")
		lines = append(lines, `# Options: "ERROR", "DEBUG", "INFO", "WARN", "TRACE"`)
		lines = append(lines, "#")
		lines = append(lines, fmt.Sprintf(`logLevel = "%s"`, c.Config.LogLevel))
	}

	if !foundLineLogPath {
		lines = append(lines, "# Log Path")
		lines = append(lines, "#")
		lines = append(lines, "# Optional")
		lines = append(lines, "#")
		if c.Config.LogPath == "" {
			lines = append(lines, `#logPath = ""`)
		} else {
			lines = append(lines, fmt.Sprintf(`logPath = "%s"`, c.Config.LogPath))
		}
	}

	if !foundLineSessionSecret {
		lines = append(lines, "# Session secret", "#", sessionSecretOutput)
	}

	return lines
}

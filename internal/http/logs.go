package http

import (
	"bufio"
	"fmt"
	"github.com/SyncYomi/SyncYomi/internal/config"
	"github.com/dustin/go-humanize"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type logsHandler struct {
	cfg *config.AppConfig
}

func newLogsHandler(cfg *config.AppConfig) *logsHandler {
	return &logsHandler{cfg: cfg}
}

func (h logsHandler) Routes(r chi.Router) {
	r.Get("/files", h.files)
	r.Get("/files/{logFile}", h.downloadFile)
}

func (h logsHandler) files(w http.ResponseWriter, r *http.Request) {
	response := LogfilesResponse{
		Files: []logFile{},
		Count: 0,
	}

	if h.cfg.Config.LogPath == "" {
		render.JSON(w, r, response)
		return
	}

	logsDir := path.Dir(h.cfg.Config.LogPath)

	// check if dir exists before walkDir
	if _, err := os.Stat(logsDir); os.IsNotExist(err) {
		render.JSON(w, r, response)
		return
	}

	var walk = func(path string, d fs.DirEntry, err error) error {
		if d.IsDir() {
			return nil
		}

		if filepath.Ext(path) == ".log" {
			i, err := d.Info()
			if err != nil {
				return err
			}

			response.Files = append(response.Files, logFile{
				Name:      d.Name(),
				SizeBytes: i.Size(),
				Size:      humanize.Bytes(uint64(i.Size())),
				UpdatedAt: i.ModTime(),
			})
		}

		return nil
	}

	if err := filepath.WalkDir(logsDir, walk); err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, errorResponse{
			Message: err.Error(),
			Status:  http.StatusInternalServerError,
		})
		return
	}

	response.Count = len(response.Files)

	render.JSON(w, r, response)
}

const redacted = "REDACTED"

const (
	secretKeys    = `api[-_]?key|passkey|authkey|secret_key|token|password|authorization`
	urlSegment    = `[^/\s"'\\?#]+`
	bareValue     = `(?:(?:bearer|basic|digest)\s+)?(?:[^\s"',&}\]\\]|\\[^"nrt])+`
	quotedValue   = `(\\?")(?:[^"\\]|\\[^"])+`
	requestTarget = `(https?://[^/\s"\\]+)/(?:[^\s"\\:]|:\S)*`
)

var (
	userInfoRegex   = regexp.MustCompile(`(?i)(https?://)[^/\s"'\\@]+:[^/\s"'\\@]+@`)
	telegramRegex   = regexp.MustCompile(`(?i)(api\.telegram\.org/bot)` + urlSegment)
	discordRegex    = regexp.MustCompile(`(?i)(discord(?:app)?\.com/api(?:/v\d+)?/webhooks/)` + urlSegment + `/` + urlSegment)
	syncAdminRegex  = regexp.MustCompile(`(?i)(/api/sync/admin/)` + urlSegment)
	postTargetRegex = regexp.MustCompile(`(\bPost \\?")` + requestTarget)
	requestToRegex  = regexp.MustCompile(`(could not make request to )` + requestTarget)
	bearerRegex     = regexp.MustCompile(`(?i)(\bbearer\s+)[^\s"',}\]\\]+`)
	keyValueRegex   = regexp.MustCompile(`(?i)(` + secretKeys + `)(\\?"?\s*[:=]\s*\[?)(?:` + quotedValue + `|` + bareValue + `)`)
)

func redactLine(line string) string {
	line = userInfoRegex.ReplaceAllString(line, "${1}"+redacted+"@")
	line = telegramRegex.ReplaceAllString(line, "${1}"+redacted)
	line = discordRegex.ReplaceAllString(line, "${1}"+redacted+"/"+redacted)
	line = syncAdminRegex.ReplaceAllString(line, "${1}"+redacted)
	line = redactRequestTarget(postTargetRegex, line)
	line = redactRequestTarget(requestToRegex, line)
	line = bearerRegex.ReplaceAllString(line, "${1}"+redacted)

	return keyValueRegex.ReplaceAllString(line, "${1}${2}${3}"+redacted)
}

func redactRequestTarget(re *regexp.Regexp, line string) string {
	return re.ReplaceAllStringFunc(line, func(match string) string {
		if strings.Contains(match, redacted) {
			return match
		}

		parts := re.FindStringSubmatch(match)

		return parts[1] + parts[2] + "/" + redacted
	})
}

func sanitizeLog(r io.Reader, w io.Writer) error {
	reader := bufio.NewReader(r)
	writer := bufio.NewWriter(w)

	for {
		line, readErr := reader.ReadString('\n')
		if line != "" {
			if _, err := writer.WriteString(redactLine(line)); err != nil {
				return err
			}
		}

		if readErr == io.EOF {
			return writer.Flush()
		}
		if readErr != nil {
			return readErr
		}
	}
}

func SanitizeLogFile(filePath string) (string, error) {
	src, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer src.Close()

	tmpFile, err := os.CreateTemp("", "sanitized-log-*.log")
	if err != nil {
		return "", err
	}

	if err := sanitizeLog(src, tmpFile); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpFile.Name())
		return "", err
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpFile.Name())
		return "", err
	}

	return tmpFile.Name(), nil
}

func (h logsHandler) downloadFile(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Config.LogPath == "" {
		render.Status(r, http.StatusNotFound)
		return
	}

	logsDir := path.Dir(h.cfg.Config.LogPath)

	// check if dir exists before walkDir
	if _, err := os.Stat(logsDir); os.IsNotExist(err) {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, errorResponse{
			Message: "log directory not found or inaccessible",
			Status:  http.StatusNotFound,
		})
		return
	}

	logFile := chi.URLParam(r, "logFile")
	if logFile == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, errorResponse{
			Message: "empty log file",
			Status:  http.StatusBadRequest,
		})
		return
	} else if !strings.Contains(logFile, ".log") {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, errorResponse{
			Message: "invalid file",
			Status:  http.StatusBadRequest,
		})
		return
	}

	filePath := filepath.Join(logsDir, logFile)

	// Sanitize the log file
	sanitizedFilePath, err := SanitizeLogFile(filePath)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, errorResponse{
			Message: err.Error(),
			Status:  http.StatusInternalServerError,
		})
		return
	}
	defer func(name string) {
		err := os.Remove(name)
		if err != nil {
			fmt.Printf("failed to remove temp file: %s", name)
		}
	}(sanitizedFilePath)

	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(logFile))
	w.Header().Set("Content-Type", "application/octet-stream")

	http.ServeFile(w, r, sanitizedFilePath)
}

type logFile struct {
	Name      string    `json:"filename"`
	SizeBytes int64     `json:"size_bytes"`
	Size      string    `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
}

type LogfilesResponse struct {
	Files []logFile `json:"files"`
	Count int       `json:"count"`
}

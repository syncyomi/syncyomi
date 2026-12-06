package http

import (
	"bufio"
	"errors"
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

const (
	redacted        = "REDACTED"
	truncatedMarker = "[line truncated]"
	maxLogLineBytes = 1 << 20
)

const (
	secretKeys     = `api[-_]?key|passkey|authkey|secret_key|token|password|authorization`
	headerKeys     = `key|token|secret|auth|cookie|password`
	urlSegment     = `[^/\s"'\\?#]+`
	authScheme     = `(?:(?:bearer|basic|digest)\s+)?`
	bareChar       = `(?:[^\s"&}\]\\]|\\[^"nrt])`
	quotedValue    = `(?:[^"\\]|\\[^"])+`
	requestTarget  = `(https?://[^/\s"\\?]+)[/?](?:[^\s"\\:]|:\S)*`
	jsonKeyPrefix  = `[A-Za-z0-9_-]*`
	minColonSecret = 8
)

var (
	userInfoRegex    = regexp.MustCompile(`(?i)(https?://)[^/\s"'\\@]+:[^/\s"'\\@]+@`)
	telegramRegex    = regexp.MustCompile(`(?i)(api\.telegram\.org/bot)` + urlSegment)
	discordRegex     = regexp.MustCompile(`(?i)(discord(?:app)?\.com/api(?:/v\d+)?/webhooks/)` + urlSegment + `/` + urlSegment)
	syncAdminRegex   = regexp.MustCompile(`(?i)(/api/sync/admin/)` + urlSegment)
	postTargetRegex  = regexp.MustCompile(`(\bPost \\?")` + requestTarget)
	urlFieldRegex    = regexp.MustCompile(`(\bURL:)` + requestTarget)
	requestToRegex   = regexp.MustCompile(`(could not make request to )` + requestTarget)
	headerValueRegex = regexp.MustCompile(`(?i)([\[ ][A-Za-z0-9-]*(?:` + headerKeys + `)[A-Za-z0-9-]*:\[)[^\]]*\]`)
	bearerRegex      = regexp.MustCompile(`(?i)(\bbearer\s+)[^\s"',}\]\\]+`)
	jsonValueRegex   = regexp.MustCompile(`(?i)(\\?"` + jsonKeyPrefix + `(?:` + secretKeys + `)\\?"\s*:\s*\\?")` + quotedValue)
	quotedEqRegex    = regexp.MustCompile(`(?i)((?:` + secretKeys + `)=\\?")` + quotedValue)
	bareEqRegex      = regexp.MustCompile(`(?i)((?:` + secretKeys + `)=)` + authScheme + bareChar + `+`)
	colonValueRegex  = regexp.MustCompile(`(?i)((?:` + secretKeys + `):\s*\[?)` + authScheme + bareChar + `{` + strconv.Itoa(minColonSecret) + `,}`)
)

func redactLine(line string) string {
	line = userInfoRegex.ReplaceAllString(line, "${1}"+redacted+"@")
	line = telegramRegex.ReplaceAllString(line, "${1}"+redacted)
	line = discordRegex.ReplaceAllString(line, "${1}"+redacted+"/"+redacted)
	line = syncAdminRegex.ReplaceAllString(line, "${1}"+redacted)
	line = redactRequestTarget(postTargetRegex, line)
	line = redactRequestTarget(urlFieldRegex, line)
	line = redactRequestTarget(requestToRegex, line)

	if strings.Contains(line, "Header:map[") {
		line = headerValueRegex.ReplaceAllString(line, "${1}"+redacted+"]")
	}

	line = bearerRegex.ReplaceAllString(line, "${1}"+redacted)
	line = jsonValueRegex.ReplaceAllString(line, "${1}"+redacted)
	line = quotedEqRegex.ReplaceAllString(line, "${1}"+redacted)
	line = bareEqRegex.ReplaceAllString(line, "${1}"+redacted)

	return colonValueRegex.ReplaceAllString(line, "${1}"+redacted)
}

func redactRequestTarget(re *regexp.Regexp, line string) string {
	var out strings.Builder
	last := 0

	for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
		out.WriteString(line[last:m[0]])

		if match := line[m[0]:m[1]]; strings.Contains(match, redacted) {
			out.WriteString(match)
		} else {
			out.WriteString(line[m[2]:m[3]])
			out.WriteString(line[m[4]:m[5]])
			out.WriteString("/" + redacted)
		}

		last = m[1]
	}

	out.WriteString(line[last:])

	return out.String()
}

func sanitizeLog(r io.Reader, w io.Writer) error {
	reader := bufio.NewReaderSize(r, maxLogLineBytes)
	writer := bufio.NewWriter(w)

	for {
		chunk, readErr := reader.ReadSlice('\n')

		switch {
		case readErr == nil || readErr == io.EOF:
			if len(chunk) > 0 {
				if _, err := writer.WriteString(redactLine(string(chunk))); err != nil {
					return err
				}
			}
			if readErr == io.EOF {
				return writer.Flush()
			}
		case errors.Is(readErr, bufio.ErrBufferFull):
			if _, err := writer.WriteString(redactLine(string(chunk)) + truncatedMarker + "\n"); err != nil {
				return err
			}
			if err := skipLine(reader); err != nil {
				return err
			}
		default:
			return readErr
		}
	}
}

func skipLine(reader *bufio.Reader) error {
	for {
		_, err := reader.ReadSlice('\n')
		if !errors.Is(err, bufio.ErrBufferFull) {
			if err == io.EOF {
				return nil
			}
			return err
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

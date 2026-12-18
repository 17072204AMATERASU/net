package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed static/*
var staticFiles embed.FS

const (
	defaultAddr       = "127.0.0.1:8080"
	defaultTimeout    = 2500 * time.Millisecond
	maxHistoryEntries = 20
)

type CheckResult struct {
	Status    string    `json:"status"`
	LatencyMS int64     `json:"latencyMs"`
	CheckedAt time.Time `json:"checkedAt"`
	Message   string    `json:"message"`
}

type Device struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	Type            string        `json:"type"`
	IntervalSeconds int           `json:"intervalSeconds"`
	Enabled         bool          `json:"enabled"`
	Status          string        `json:"status"`
	LatencyMS       int64         `json:"latencyMs"`
	LastChecked     *time.Time    `json:"lastChecked,omitempty"`
	Message         string        `json:"message"`
	History         []CheckResult `json:"history"`
}

type deviceInput struct {
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Type            string `json:"type"`
	IntervalSeconds int    `json:"intervalSeconds"`
	Enabled         *bool  `json:"enabled"`
}

type App struct {
	mu       sync.RWMutex
	devices  map[string]Device
	checking map[string]bool
	dataFile string
}

func main() {
	dataFile := os.Getenv("NETWATCH_DATA")
	if dataFile == "" {
		dataFile = "data/devices.json"
	}

	app := &App{
		devices:  make(map[string]Device),
		checking: make(map[string]bool),
		dataFile: dataFile,
	}
	if err := app.load(); err != nil {
		log.Fatalf("não foi possível carregar os dados: %v", err)
	}
	go app.monitorLoop()

	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatalf("não foi possível carregar a interface: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(staticFS)))
	mux.HandleFunc("/api/health", app.handleHealth)
	mux.HandleFunc("/api/devices", app.handleDevices)
	mux.HandleFunc("/api/devices/", app.handleDevice)
	mux.HandleFunc("/api/summary", app.handleSummary)

	addr := os.Getenv("NETWATCH_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           securityHeaders(loggingMiddleware(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("NetWatch Go iniciado em http://%s", addr)
	log.Printf("Arquivo de dados: %s", dataFile)
	if strings.HasPrefix(addr, "0.0.0.0:") || strings.HasPrefix(addr, ":") {
		log.Printf("AVISO: servidor acessível por interfaces de rede; use firewall e não exponha diretamente à internet")
	}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("erro no servidor HTTP: %v", err)
	}
}

func (a *App) load() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0750); err != nil {
		return err
	}
	contents, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var devices []Device
	if err := json.Unmarshal(contents, &devices); err != nil {
		return fmt.Errorf("JSON inválido em %s: %w", a.dataFile, err)
	}
	for _, d := range devices {
		if d.ID == "" {
			continue
		}
		if d.History == nil {
			d.History = []CheckResult{}
		}
		if len(d.History) > maxHistoryEntries {
			d.History = d.History[:maxHistoryEntries]
		}
		a.devices[d.ID] = d
	}
	return nil
}

func (a *App) saveLocked() error {
	devices := make([]Device, 0, len(a.devices))
	for _, d := range a.devices {
		devices = append(devices, d)
	}
	sort.Slice(devices, func(i, j int) bool {
		left := strings.ToLower(devices[i].Name)
		right := strings.ToLower(devices[j].Name)
		if left == right {
			return devices[i].ID < devices[j].ID
		}
		return left < right
	})
	contents, err := json.MarshalIndent(devices, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0750); err != nil {
		return err
	}
	tmp := a.dataFile + ".tmp"
	if err := os.WriteFile(tmp, contents, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, a.dataFile)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "NetWatch Go"})
}

func (a *App) handleDevices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.RLock()
		devices := make([]Device, 0, len(a.devices))
		for _, d := range a.devices {
			devices = append(devices, d)
		}
		a.mu.RUnlock()
		sort.Slice(devices, func(i, j int) bool {
			left := strings.ToLower(devices[i].Name)
			right := strings.ToLower(devices[j].Name)
			if left == right {
				return devices[i].ID < devices[j].ID
			}
			return left < right
		})
		writeJSON(w, http.StatusOK, devices)
	case http.MethodPost:
		var input deviceInput
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := validateDevice(input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		enabled := true
		if input.Enabled != nil {
			enabled = *input.Enabled
		}
		id, err := newID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "não foi possível gerar o identificador do dispositivo")
			return
		}
		d := Device{
			ID: id, Name: strings.TrimSpace(input.Name), Host: strings.TrimSpace(input.Host),
			Port: input.Port, Type: normalizeType(input.Type), IntervalSeconds: input.IntervalSeconds,
			Enabled: enabled, Status: "unknown", Message: "Aguardando primeira verificação", History: []CheckResult{},
		}
		a.mu.Lock()
		a.devices[d.ID] = d
		err = a.saveLocked()
		if err != nil {
			delete(a.devices, d.ID)
		}
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "não foi possível salvar o dispositivo")
			return
		}
		writeJSON(w, http.StatusCreated, d)
		if d.Enabled {
			a.startCheck(d.ID, false)
		}
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

func (a *App) handleDevice(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/devices/"), "/")
	parts := strings.Split(path, "/")
	if path == "" || parts[0] == "" {
		writeError(w, http.StatusNotFound, "dispositivo não encontrado")
		return
	}
	id := parts[0]
	if len(parts) == 2 && parts[1] == "check" {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		started, reason := a.startCheck(id, true)
		if !started && reason == "not_found" {
			writeError(w, http.StatusNotFound, "dispositivo não encontrado")
			return
		}
		if !started {
			writeError(w, http.StatusConflict, "já existe uma verificação em andamento para este dispositivo")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"message": "verificação iniciada"})
		return
	}
	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, http.MethodDelete)
		return
	}
	a.mu.Lock()
	existing, ok := a.devices[id]
	if !ok {
		a.mu.Unlock()
		writeError(w, http.StatusNotFound, "dispositivo não encontrado")
		return
	}
	delete(a.devices, id)
	err := a.saveLocked()
	if err != nil {
		a.devices[id] = existing
	}
	a.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "não foi possível salvar a alteração")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	summary := map[string]int{"total": len(a.devices), "online": 0, "offline": 0, "unknown": 0, "disabled": 0}
	for _, d := range a.devices {
		if !d.Enabled {
			summary["disabled"]++
		}
		switch d.Status {
		case "online":
			summary["online"]++
		case "offline":
			summary["offline"]++
		default:
			summary["unknown"]++
		}
	}
	writeJSON(w, http.StatusOK, summary)
}

func validateDevice(in deviceInput) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return errors.New("informe um nome com até 80 caracteres")
	}
	host := strings.TrimSpace(in.Host)
	if !validHost(host) {
		return errors.New("informe um hostname ou endereço IP válido, sem protocolo ou caminho")
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("a porta deve estar entre 1 e 65535")
	}
	if in.IntervalSeconds < 5 || in.IntervalSeconds > 3600 {
		return errors.New("o intervalo deve estar entre 5 e 3600 segundos")
	}
	return nil
}

func validHost(host string) bool {
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\\t\r\n") {
		return false
	}
	if address, err := netip.ParseAddr(host); err == nil && address.IsValid() {
		return true
	}
	if strings.ContainsAny(host, ":%") {
		return false
	}

	name := strings.TrimSuffix(host, ".")
	if name == "" {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, character := range label {
			if !((character >= 'a' && character <= 'z') ||
				(character >= 'A' && character <= 'Z') ||
				(character >= '0' && character <= '9') ||
				character == '-') {
				return false
			}
		}
	}
	return true
}

func normalizeType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "roteador", "switch", "servidor", "impressora", "access point", "outro":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "outro"
	}
}

func (a *App) monitorLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		a.mu.RLock()
		due := make([]string, 0)
		for id, d := range a.devices {
			if !d.Enabled || a.checking[id] {
				continue
			}
			if d.LastChecked == nil || now.Sub(*d.LastChecked) >= time.Duration(d.IntervalSeconds)*time.Second {
				due = append(due, id)
			}
		}
		a.mu.RUnlock()
		for _, id := range due {
			a.startCheck(id, false)
		}
	}
}

func (a *App) startCheck(id string, manual bool) (bool, string) {
	a.mu.Lock()
	if a.checking[id] {
		a.mu.Unlock()
		return false, "in_progress"
	}
	d, ok := a.devices[id]
	if !ok {
		a.mu.Unlock()
		return false, "not_found"
	}
	if !d.Enabled && !manual {
		a.mu.Unlock()
		return false, "disabled"
	}
	a.checking[id] = true
	a.mu.Unlock()
	go a.runCheck(id, d)
	return true, "started"
}

func (a *App) runCheck(id string, d Device) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	address := net.JoinHostPort(d.Host, strconv.Itoa(d.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	latency := time.Since(started).Milliseconds()
	if conn != nil {
		_ = conn.Close()
	}

	result := CheckResult{CheckedAt: time.Now(), LatencyMS: latency}
	if err != nil {
		result.Status = "offline"
		result.Message = friendlyNetworkError(err)
	} else {
		result.Status = "online"
		result.Message = "Conexão TCP estabelecida"
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.checking, id)
	current, stillExists := a.devices[id]
	if !stillExists {
		return
	}
	current.Status = result.Status
	current.LatencyMS = result.LatencyMS
	current.LastChecked = &result.CheckedAt
	current.Message = result.Message
	current.History = append([]CheckResult{result}, current.History...)
	if len(current.History) > maxHistoryEntries {
		current.History = current.History[:maxHistoryEntries]
	}
	a.devices[id] = current
	if err := a.saveLocked(); err != nil {
		log.Printf("erro ao salvar resultado de %s: %v", id, err)
	}
}

func friendlyNetworkError(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "Tempo limite de conexão excedido"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "Tempo limite de conexão excedido"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && strings.Contains(strings.ToLower(opErr.Error()), "refused") {
		return "Conexão recusada: verifique se o serviço está ativo nessa porta"
	}
	return "Sem conexão TCP: verifique host, porta, rota e firewall"
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1048576)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("JSON inválido: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("JSON inválido: conteúdo adicional após o objeto")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "método HTTP não permitido")
}

func newID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	encoded := hex.EncodeToString(value[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'self'")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
	})
}

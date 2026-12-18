package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateDevice(t *testing.T) {
	good := deviceInput{Name: "Servidor", Host: "127.0.0.1", Port: 8080, Type: "servidor", IntervalSeconds: 30}
	if err := validateDevice(good); err != nil {
		t.Fatalf("entrada válida rejeitada: %v", err)
	}
	cases := []struct {
		name  string
		input deviceInput
	}{
		{"nome vazio", deviceInput{Host: "127.0.0.1", Port: 80, IntervalSeconds: 30}},
		{"porta inválida", deviceInput{Name: "Servidor", Host: "127.0.0.1", Port: 65536, IntervalSeconds: 30}},
		{"intervalo curto", deviceInput{Name: "Servidor", Host: "127.0.0.1", Port: 80, IntervalSeconds: 2}},
		{"host com caminho", deviceInput{Name: "Servidor", Host: "http://example.com/path", Port: 80, IntervalSeconds: 30}},
		{"hostname com label vazio", deviceInput{Name: "Servidor", Host: "srv..local", Port: 80, IntervalSeconds: 30}},
		{"hostname com hífen inicial", deviceInput{Name: "Servidor", Host: "-srv.local", Port: 80, IntervalSeconds: 30}},
		{"ipv6 malformado", deviceInput{Name: "Servidor", Host: "2001:db8:::1", Port: 80, IntervalSeconds: 30}},
		{"nome acima do limite", deviceInput{Name: strings.Repeat("á", 81), Host: "127.0.0.1", Port: 80, IntervalSeconds: 30}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateDevice(tc.input); err == nil {
				t.Fatal("esperava erro de validação")
			}
		})
	}
	if err := validateDevice(deviceInput{Name: strings.Repeat("á", 80), Host: "2001:db8::1", Port: 443, IntervalSeconds: 30}); err != nil {
		t.Fatalf("entrada válida com IPv6 e caracteres multibyte rejeitada: %v", err)
	}
}

func TestNormalizeType(t *testing.T) {
	if got := normalizeType(" SWITCH "); got != "switch" {
		t.Fatalf("normalizeType() = %q, esperado switch", got)
	}
	if got := normalizeType("desconhecido"); got != "outro" {
		t.Fatalf("normalizeType() = %q, esperado outro", got)
	}
}

func TestDecodeJSONRejectsTrailingValue(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/devices", strings.NewReader(`{"name":"Servidor"} {"name":"Outro"}`))
	var input deviceInput
	if err := decodeJSON(httptest.NewRecorder(), request, &input); err == nil {
		t.Fatal("esperava erro para JSON com um segundo valor após o objeto")
	}
}

func TestManualCheckRunsWhenPeriodicMonitoringIsDisabled(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("não foi possível iniciar listener TCP de teste: %v", err)
	}
	defer listener.Close()
	address := listener.Addr().(*net.TCPAddr)
	const deviceID = "device-disabled"
	app := &App{
		devices: map[string]Device{deviceID: {
			ID: deviceID, Name: "Servidor de teste", Host: "127.0.0.1", Port: address.Port,
			Type: "servidor", IntervalSeconds: 30, Enabled: false, Status: "unknown", History: []CheckResult{},
		}},
		checking: make(map[string]bool), dataFile: filepath.Join(t.TempDir(), "devices.json"),
	}
	request := httptest.NewRequest(http.MethodPost, "/api/devices/"+deviceID+"/check", nil)
	response := httptest.NewRecorder()
	app.handleDevice(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("POST /check retornou %d; esperado %d. Body: %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		app.mu.RLock()
		device := app.devices[deviceID]
		checked := device.LastChecked != nil
		app.mu.RUnlock()
		if checked {
			if device.Status != "online" {
				t.Fatalf("verificação manual terminou com status %q; esperado online", device.Status)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("a verificação manual não foi concluída dentro do prazo")
}

func TestManualCheckReturnsConflictWhenAlreadyRunning(t *testing.T) {
	const deviceID = "device-busy"
	app := &App{
		devices:  map[string]Device{deviceID: {ID: deviceID, Name: "Servidor", Host: "127.0.0.1", Port: 80, Enabled: false}},
		checking: map[string]bool{deviceID: true}, dataFile: filepath.Join(t.TempDir(), "devices.json"),
	}
	request := httptest.NewRequest(http.MethodPost, "/api/devices/"+deviceID+"/check", nil)
	response := httptest.NewRecorder()
	app.handleDevice(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("POST /check retornou %d; esperado %d", response.Code, http.StatusConflict)
	}
}

func TestFailedPersistenceRollsBackCreateAndDelete(t *testing.T) {
	tempDir := t.TempDir()
	blocker := filepath.Join(tempDir, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	dataFile := filepath.Join(blocker, "devices.json")
	app := &App{devices: make(map[string]Device), checking: make(map[string]bool), dataFile: dataFile}
	createBody := `{"name":"Servidor","host":"127.0.0.1","port":80,"type":"servidor","intervalSeconds":30,"enabled":false}`
	createRequest := httptest.NewRequest(http.MethodPost, "/api/devices", strings.NewReader(createBody))
	createResponse := httptest.NewRecorder()
	app.handleDevices(createResponse, createRequest)
	if createResponse.Code != http.StatusInternalServerError {
		t.Fatalf("POST /api/devices retornou %d; esperado %d", createResponse.Code, http.StatusInternalServerError)
	}
	if len(app.devices) != 0 {
		t.Fatal("dispositivo permaneceu em memória após falha ao salvar")
	}
	device := Device{ID: "existing", Name: "Servidor", Host: "127.0.0.1", Port: 80, Enabled: false}
	app.devices[device.ID] = device
	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/devices/"+device.ID, nil)
	deleteResponse := httptest.NewRecorder()
	app.handleDevice(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusInternalServerError {
		t.Fatalf("DELETE /api/devices/{id} retornou %d; esperado %d", deleteResponse.Code, http.StatusInternalServerError)
	}
	if got, ok := app.devices[device.ID]; !ok || got.Name != device.Name {
		t.Fatal("dispositivo não foi restaurado em memória após falha ao salvar exclusão")
	}
}

func TestNewIDIsUniqueAndUUIDShaped(t *testing.T) {
	first, err := newID()
	if err != nil {
		t.Fatalf("newID retornou erro: %v", err)
	}
	second, err := newID()
	if err != nil {
		t.Fatalf("newID retornou erro: %v", err)
	}
	if first == second {
		t.Fatal("newID gerou dois identificadores iguais")
	}
	if len(first) != 36 || first[8] != '-' || first[13] != '-' || first[18] != '-' || first[23] != '-' {
		t.Fatalf("identificador não está no formato UUID: %q", first)
	}
}

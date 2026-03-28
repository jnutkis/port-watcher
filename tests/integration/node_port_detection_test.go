package integration

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/james/node-port-manager/internal/collector/windows"
	"github.com/james/node-port-manager/internal/detect"
	"github.com/james/node-port-manager/internal/model"
	"github.com/james/node-port-manager/internal/process"
	"github.com/james/node-port-manager/internal/snapshot"
)

type nodeServer struct {
	Cmd  *exec.Cmd
	Port uint32
}

func TestReadAdvertisedPort(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    uint32
		wantErr bool
	}{
		{name: "reads newline terminated port", input: "32123\n", want: 32123},
		{name: "rejects non numeric value", input: "node-ready\n", wantErr: true},
		{name: "rejects zero port", input: "0\n", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readAdvertisedPort(strings.NewReader(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatal("readAdvertisedPort() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("readAdvertisedPort() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("readAdvertisedPort() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSelectObservedNodeRowsForPort(t *testing.T) {
	rows := []model.PortRecord{
		{LocalPort: 32123, PID: 999, ProcessName: "powershell.exe"},
		{LocalPort: 32123, PID: 4242, ProcessName: "node.exe", CommandLine: "node -e ...", IsNode: true, NodeReason: "process-name"},
		{LocalPort: 43117, PID: 123, ProcessName: "portwatch.exe", IsNode: false},
	}

	nodeRow, exactPIDRow := selectObservedNodeRowsForPort(rows, 32123, 4242)
	if nodeRow == nil {
		t.Fatal("nodeRow = nil, want observed node row")
	}
	if exactPIDRow == nil {
		t.Fatal("exactPIDRow = nil, want exact PID row")
	}
	if nodeRow.PID != 4242 || exactPIDRow.PID != 4242 {
		t.Fatalf("unexpected row selection: nodeRow=%+v exactPIDRow=%+v", *nodeRow, *exactPIDRow)
	}
	if !exactPIDRow.IsNode {
		t.Fatalf("exactPIDRow.IsNode = %v, want true", exactPIDRow.IsNode)
	}
}

func TestNodePortDetectionIntegration(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("integration test is Windows-only")
	}

	server := startNodeHTTPServer(t)
	rows := waitForObservedNodeRows(t, server.Port)
	nodeRow, exactPIDRow := selectObservedNodeRowsForPort(rows, server.Port, int32(server.Cmd.Process.Pid))

	if nodeRow == nil {
		t.Fatalf("did not observe a node-marked port row for port %d; rows=%+v", server.Port, rows)
	}
	if nodeRow.NodeReason == "" {
		t.Fatalf("NodeReason = empty, want detection reason; row=%+v", *nodeRow)
	}
	if nodeRow.ProcessName == "" && !strings.Contains(strings.ToLower(nodeRow.CommandLine), "node") {
		t.Fatalf("expected detected row to look like a real node process, row=%+v", *nodeRow)
	}
	if exactPIDRow != nil {
		if !exactPIDRow.IsNode {
			t.Fatalf("exact PID row IsNode = %v, want true; row=%+v", exactPIDRow.IsNode, *exactPIDRow)
		}
		if exactPIDRow.NodeReason == "" {
			t.Fatalf("exact PID row NodeReason = empty, want detection reason; row=%+v", *exactPIDRow)
		}
	}
}

func startNodeHTTPServer(t *testing.T) nodeServer {
	t.Helper()

	nodePath, ok := findNodeExecutable()
	if !ok {
		t.Skip("node.exe not installed; skipping optional Node integration test")
	}

	script := `
const http = require("http");
const server = http.createServer((req, res) => {
  res.writeHead(200, {"Content-Type": "text/plain"});
  res.end("ok");
});
server.listen(0, "127.0.0.1", () => {
  process.stdout.write(String(server.address().port) + "\n");
});
setInterval(() => {}, 1000);
`

	cmd := exec.Command(nodePath, "-e", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("cmd.StdoutPipe() error = %v", err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("cmd.Start() error = %v", err)
	}

	port := readListeningPort(t, stdout, cmd, stderr)

	t.Cleanup(func() {
		terminateProcess(cmd)
	})

	waitForHTTPServer(t, port)

	return nodeServer{Cmd: cmd, Port: port}
}

func readAdvertisedPort(reader io.Reader) (uint32, error) {
	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil {
		return 0, err
	}

	value := strings.TrimSpace(line)
	port, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parse advertised port %q: %w", value, err)
	}
	if port == 0 {
		return 0, fmt.Errorf("advertised port must be greater than zero")
	}

	return uint32(port), nil
}

func readListeningPort(t *testing.T, stdout io.ReadCloser, cmd *exec.Cmd, stderr *bytes.Buffer) uint32 {
	t.Helper()

	type result struct {
		port uint32
		err  error
	}

	results := make(chan result, 1)
	go func() {
		port, err := readAdvertisedPort(stdout)
		results <- result{port: port, err: err}
	}()

	select {
	case res := <-results:
		if res.err != nil {
			t.Fatalf("readAdvertisedPort() error = %v; stderr=%s", res.err, stderr.String())
		}
		return res.port
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for node server to advertise its listening port; stderr=%s", stderr.String())
		return 0
	}
}

func waitForObservedNodeRows(t *testing.T, port uint32) []model.PortRecord {
	t.Helper()

	snapSvc := snapshot.NewService(10)
	snapSvc.Collector = &liveEnrichingCollector{
		collector: windows.NewService(),
		procSvc:   process.NewService(),
	}

	deadline := time.Now().Add(15 * time.Second)
	var lastRows []model.PortRecord

	for time.Now().Before(deadline) {
		rows, _, err := snapSvc.Refresh(time.Now())
		if err == nil {
			lastRows = rows
			for _, row := range rows {
				if row.LocalPort == port && row.IsNode {
					return rows
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}

	return lastRows
}

type liveEnrichingCollector struct {
	collector interface {
		Collect() ([]model.PortRecord, error)
	}
	procSvc process.Service
}

func (c *liveEnrichingCollector) Collect() ([]model.PortRecord, error) {
	rows, err := c.collector.Collect()
	if err != nil {
		return nil, err
	}

	for i := range rows {
		c.enrich(&rows[i])
	}

	return rows, nil
}

func (c *liveEnrichingCollector) enrich(row *model.PortRecord) {
	info, err := c.procSvc.Lookup(row.PID)
	if err != nil {
		row.ProcessName = fmt.Sprintf("PID %d", row.PID)
		return
	}

	row.ProcessName = info.ProcessName
	row.ExecutablePath = info.ExecutablePath
	row.CommandLine = info.CommandLine
	row.IsNode, row.NodeReason = detect.DetectNode(info.ProcessName, info.CommandLine)
}

func findNodeExecutable() (string, bool) {
	candidates := []string{"node.exe", "node"}
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			return path, true
		}
	}

	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base == "" {
			continue
		}
		path := filepath.Join(base, "nodejs", "node.exe")
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
	}

	return "", false
}

func selectObservedNodeRowsForPort(rows []model.PortRecord, port uint32, expectedPID int32) (*model.PortRecord, *model.PortRecord) {
	var nodeRow *model.PortRecord
	var exactPIDRow *model.PortRecord

	for i := range rows {
		row := &rows[i]
		if row.LocalPort != port {
			continue
		}
		if row.PID == expectedPID {
			exactPIDRow = row
		}
		if row.IsNode && (nodeRow == nil || row.PID == expectedPID) {
			nodeRow = row
		}
	}

	return nodeRow, exactPIDRow
}

func waitForHTTPServer(t *testing.T, port uint32) {
	t.Helper()

	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("node HTTP server on port %d did not become ready", port)
}

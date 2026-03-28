package windows

import (
	"encoding/binary"
	"net"
	"testing"

	xwindows "golang.org/x/sys/windows"
)

func TestNormalizeTCPRow(t *testing.T) {
	row := tcpRowFixture(3000, "0.0.0.0", 5173, "127.0.0.1", 49812, tcpStateListen)

	record := normalizeTCPRow(row)

	if record.Protocol != "tcp" {
		t.Fatalf("Protocol = %q, want %q", record.Protocol, "tcp")
	}
	if record.PID != 3000 {
		t.Fatalf("PID = %d, want %d", record.PID, 3000)
	}
	if record.LocalAddress != "0.0.0.0" {
		t.Fatalf("LocalAddress = %q, want %q", record.LocalAddress, "0.0.0.0")
	}
	if record.LocalPort != 5173 {
		t.Fatalf("LocalPort = %d, want %d", record.LocalPort, 5173)
	}
	if record.RemoteAddress != "127.0.0.1" {
		t.Fatalf("RemoteAddress = %q, want %q", record.RemoteAddress, "127.0.0.1")
	}
	if record.RemotePort != 49812 {
		t.Fatalf("RemotePort = %d, want %d", record.RemotePort, 49812)
	}
	if record.State != "LISTEN" {
		t.Fatalf("State = %q, want %q", record.State, "LISTEN")
	}
}

func TestNormalizeUDPRow(t *testing.T) {
	row := udpRowFixture(4242, "127.0.0.1", 5353)

	record := normalizeUDPRow(row)

	if record.Protocol != "udp" {
		t.Fatalf("Protocol = %q, want %q", record.Protocol, "udp")
	}
	if record.PID != 4242 {
		t.Fatalf("PID = %d, want %d", record.PID, 4242)
	}
	if record.LocalAddress != "127.0.0.1" {
		t.Fatalf("LocalAddress = %q, want %q", record.LocalAddress, "127.0.0.1")
	}
	if record.LocalPort != 5353 {
		t.Fatalf("LocalPort = %d, want %d", record.LocalPort, 5353)
	}
	if record.RemoteAddress != "" || record.RemotePort != 0 || record.State != "" {
		t.Fatalf("unexpected UDP extras: %+v", record)
	}
}

func TestParseTCPTable(t *testing.T) {
	buffer := tcpTableFixture(
		tcpRowFixture(3000, "0.0.0.0", 5173, "127.0.0.1", 49812, tcpStateListen),
		tcpRowFixture(4242, "127.0.0.1", 3000, "127.0.0.1", 54000, tcpStateEstablished),
	)

	records, err := parseTCPTable(buffer)
	if err != nil {
		t.Fatalf("parseTCPTable() error = %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("len(records) = %d, want %d", len(records), 2)
	}
	if records[1].State != "ESTABLISHED" {
		t.Fatalf("records[1].State = %q, want %q", records[1].State, "ESTABLISHED")
	}
}

func TestParseUDPTable(t *testing.T) {
	buffer := udpTableFixture(
		udpRowFixture(4242, "127.0.0.1", 5353),
		udpRowFixture(9999, "0.0.0.0", 3000),
	)

	records, err := parseUDPTable(buffer)
	if err != nil {
		t.Fatalf("parseUDPTable() error = %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("len(records) = %d, want %d", len(records), 2)
	}
	if records[1].PID != 9999 || records[1].LocalPort != 3000 {
		t.Fatalf("unexpected record: %+v", records[1])
	}
}

func TestFetchTableWithCallerRetriesUntilSuccess(t *testing.T) {
	attempts := 0
	buffer, err := fetchTableWithCaller(func(dst []byte, size *uint32, tableClass uint32) xwindows.Errno {
		attempts++
		if tableClass != tcpTableOwnerPIDAll {
			t.Fatalf("tableClass = %d, want %d", tableClass, tcpTableOwnerPIDAll)
		}
		if attempts <= 4 {
			*size = uint32(4 + attempts)
			return xwindows.ERROR_INSUFFICIENT_BUFFER
		}

		copy(dst, []byte{1, 2, 3, 4, 5, 6, 7, 8})
		*size = 8
		return 0
	}, tcpTableOwnerPIDAll)
	if err != nil {
		t.Fatalf("fetchTableWithCaller() error = %v", err)
	}
	if attempts != 5 {
		t.Fatalf("attempts = %d, want %d", attempts, 5)
	}
	if got, want := buffer, []byte{1, 2, 3, 4, 5, 6, 7, 8}; string(got) != string(want) {
		t.Fatalf("buffer = %v, want %v", got, want)
	}
}

func TestParseTCPTableFromRawListeningBuffer(t *testing.T) {
	buffer := []byte{
		0x01, 0x00, 0x00, 0x00,
		0x02, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x14, 0x35, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0xB8, 0x0B, 0x00, 0x00,
	}

	records, err := parseTCPTable(buffer)
	if err != nil {
		t.Fatalf("parseTCPTable() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want %d", len(records), 1)
	}
	record := records[0]
	if record.LocalAddress != "0.0.0.0" || record.LocalPort != 5173 || record.State != "LISTEN" || record.PID != 3000 {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestParseTCPTableFromRawEstablishedBuffer(t *testing.T) {
	buffer := []byte{
		0x01, 0x00, 0x00, 0x00,
		0x05, 0x00, 0x00, 0x00,
		0x7F, 0x00, 0x00, 0x01,
		0x0B, 0xB8, 0x00, 0x00,
		0x08, 0x08, 0x08, 0x08,
		0x01, 0xBB, 0x00, 0x00,
		0x39, 0x30, 0x00, 0x00,
	}

	records, err := parseTCPTable(buffer)
	if err != nil {
		t.Fatalf("parseTCPTable() error = %v", err)
	}
	record := records[0]
	if record.LocalAddress != "127.0.0.1" || record.LocalPort != 3000 {
		t.Fatalf("unexpected local endpoint: %+v", record)
	}
	if record.RemoteAddress != "8.8.8.8" || record.RemotePort != 443 {
		t.Fatalf("unexpected remote endpoint: %+v", record)
	}
	if record.State != "ESTABLISHED" || record.PID != 12345 {
		t.Fatalf("unexpected state/pid: %+v", record)
	}
}

func TestParseUDPTableFromRawBuffer(t *testing.T) {
	buffer := []byte{
		0x01, 0x00, 0x00, 0x00,
		0x7F, 0x00, 0x00, 0x01,
		0x14, 0xE9, 0x00, 0x00,
		0x92, 0x10, 0x00, 0x00,
	}

	records, err := parseUDPTable(buffer)
	if err != nil {
		t.Fatalf("parseUDPTable() error = %v", err)
	}
	record := records[0]
	if record.LocalAddress != "127.0.0.1" || record.LocalPort != 5353 || record.PID != 4242 {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestNormalizeTCP6Row(t *testing.T) {
	row := tcp6RowFixture(13536, "::1", 0, 5173, "::", 0, 0, tcpStateListen)

	record := normalizeTCP6Row(row)

	if record.Protocol != "tcp" {
		t.Fatalf("Protocol = %q, want %q", record.Protocol, "tcp")
	}
	if record.PID != 13536 {
		t.Fatalf("PID = %d, want %d", record.PID, 13536)
	}
	if record.LocalAddress != "::1" {
		t.Fatalf("LocalAddress = %q, want %q", record.LocalAddress, "::1")
	}
	if record.LocalPort != 5173 {
		t.Fatalf("LocalPort = %d, want %d", record.LocalPort, 5173)
	}
	if record.RemoteAddress != "::" {
		t.Fatalf("RemoteAddress = %q, want %q", record.RemoteAddress, "::")
	}
	if record.RemotePort != 0 {
		t.Fatalf("RemotePort = %d, want %d", record.RemotePort, 0)
	}
	if record.State != "LISTEN" {
		t.Fatalf("State = %q, want %q", record.State, "LISTEN")
	}
}

func TestParseTCP6TableFromRawListeningBuffer(t *testing.T) {
	buffer := tcp6TableFixture(
		tcp6RowFixture(13536, "::1", 0, 5173, "::", 0, 0, tcpStateListen),
	)

	records, err := parseTCP6Table(buffer)
	if err != nil {
		t.Fatalf("parseTCP6Table() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want %d", len(records), 1)
	}
	record := records[0]
	if record.LocalAddress != "::1" || record.LocalPort != 5173 || record.State != "LISTEN" || record.PID != 13536 {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestParseUDP6TableFromRawBuffer(t *testing.T) {
	buffer := udp6TableFixture(
		udp6RowFixture(4242, "::1", 0, 5353),
	)

	records, err := parseUDP6Table(buffer)
	if err != nil {
		t.Fatalf("parseUDP6Table() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want %d", len(records), 1)
	}
	record := records[0]
	if record.LocalAddress != "::1" || record.LocalPort != 5353 || record.PID != 4242 {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestServiceCollectIncludesIPv6Records(t *testing.T) {
	service := &Service{api: fakeTableAPI{
		tcp:  tcpTableFixture(tcpRowFixture(3000, "127.0.0.1", 3000, "0.0.0.0", 0, tcpStateListen)),
		udp:  udpTableFixture(),
		tcp6: tcp6TableFixture(tcp6RowFixture(13536, "::1", 0, 5173, "::", 0, 0, tcpStateListen)),
		udp6: udp6TableFixture(udp6RowFixture(4242, "::1", 0, 5353)),
	}}

	records, err := service.Collect()
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	if len(records) != 3 {
		t.Fatalf("len(records) = %d, want %d", len(records), 3)
	}

	var sawTCP6, sawUDP6 bool
	for _, record := range records {
		if record.LocalAddress == "::1" && record.LocalPort == 5173 && record.PID == 13536 && record.Protocol == "tcp" {
			sawTCP6 = true
		}
		if record.LocalAddress == "::1" && record.LocalPort == 5353 && record.PID == 4242 && record.Protocol == "udp" {
			sawUDP6 = true
		}
	}

	if !sawTCP6 || !sawUDP6 {
		t.Fatalf("missing IPv6 records in collect output: %+v", records)
	}
}

func tcpRowFixture(pid uint32, localAddress string, localPort uint16, remoteAddress string, remotePort uint16, state uint32) tcpRow {
	return tcpRow{
		owningPID:  pid,
		state:      state,
		localAddr:  ipv4ToUint32(localAddress),
		localPort:  portToUint32(localPort),
		remoteAddr: ipv4ToUint32(remoteAddress),
		remotePort: portToUint32(remotePort),
	}
}

func udpRowFixture(pid uint32, localAddress string, localPort uint16) udpRow {
	return udpRow{
		owningPID: pid,
		localAddr: ipv4ToUint32(localAddress),
		localPort: portToUint32(localPort),
	}
}

func ipv4ToUint32(address string) uint32 {
	ip := net.ParseIP(address).To4()
	if ip == nil {
		panic("invalid IPv4 fixture address: " + address)
	}
	return binary.LittleEndian.Uint32(ip)
}

func portToUint32(port uint16) uint32 {
	var data [4]byte
	binary.BigEndian.PutUint16(data[:2], port)
	return binary.LittleEndian.Uint32(data[:])
}

func tcpTableFixture(rows ...tcpRow) []byte {
	buffer := make([]byte, 4, 4+len(rows)*24)
	binary.LittleEndian.PutUint32(buffer[:4], uint32(len(rows)))
	for _, row := range rows {
		buffer = appendUint32(buffer, row.state)
		buffer = appendUint32(buffer, row.localAddr)
		buffer = appendUint32(buffer, row.localPort)
		buffer = appendUint32(buffer, row.remoteAddr)
		buffer = appendUint32(buffer, row.remotePort)
		buffer = appendUint32(buffer, row.owningPID)
	}
	return buffer
}

func udpTableFixture(rows ...udpRow) []byte {
	buffer := make([]byte, 4, 4+len(rows)*12)
	binary.LittleEndian.PutUint32(buffer[:4], uint32(len(rows)))
	for _, row := range rows {
		buffer = appendUint32(buffer, row.localAddr)
		buffer = appendUint32(buffer, row.localPort)
		buffer = appendUint32(buffer, row.owningPID)
	}
	return buffer
}

func appendUint32(buffer []byte, value uint32) []byte {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], value)
	return append(buffer, data[:]...)
}

type fakeTableAPI struct {
	tcp  []byte
	udp  []byte
	tcp6 []byte
	udp6 []byte
}

func (f fakeTableAPI) tcpTable() ([]byte, error) {
	return f.tcp, nil
}

func (f fakeTableAPI) udpTable() ([]byte, error) {
	return f.udp, nil
}

func (f fakeTableAPI) tcp6Table() ([]byte, error) {
	return f.tcp6, nil
}

func (f fakeTableAPI) udp6Table() ([]byte, error) {
	return f.udp6, nil
}

func tcp6RowFixture(pid uint32, localAddress string, localScopeID uint32, localPort uint16, remoteAddress string, remoteScopeID uint32, remotePort uint16, state uint32) tcp6Row {
	return tcp6Row{
		localAddr:     ipv6ToBytes(localAddress),
		localScopeID:  uint32ToNetworkUint32(localScopeID),
		localPort:     portToUint32(localPort),
		remoteAddr:    ipv6ToBytes(remoteAddress),
		remoteScopeID: uint32ToNetworkUint32(remoteScopeID),
		remotePort:    portToUint32(remotePort),
		state:         state,
		owningPID:     pid,
	}
}

func udp6RowFixture(pid uint32, localAddress string, localScopeID uint32, localPort uint16) udp6Row {
	return udp6Row{
		localAddr:    ipv6ToBytes(localAddress),
		localScopeID: uint32ToNetworkUint32(localScopeID),
		localPort:    portToUint32(localPort),
		owningPID:    pid,
	}
}

func ipv6ToBytes(address string) [16]byte {
	ip := net.ParseIP(address).To16()
	if ip == nil {
		panic("invalid IPv6 fixture address: " + address)
	}
	var out [16]byte
	copy(out[:], ip)
	return out
}

func uint32ToNetworkUint32(value uint32) uint32 {
	var data [4]byte
	binary.BigEndian.PutUint32(data[:], value)
	return binary.LittleEndian.Uint32(data[:])
}

func tcp6TableFixture(rows ...tcp6Row) []byte {
	buffer := make([]byte, 4, 4+len(rows)*56)
	binary.LittleEndian.PutUint32(buffer[:4], uint32(len(rows)))
	for _, row := range rows {
		buffer = append(buffer, row.localAddr[:]...)
		buffer = appendUint32(buffer, row.localScopeID)
		buffer = appendUint32(buffer, row.localPort)
		buffer = append(buffer, row.remoteAddr[:]...)
		buffer = appendUint32(buffer, row.remoteScopeID)
		buffer = appendUint32(buffer, row.remotePort)
		buffer = appendUint32(buffer, row.state)
		buffer = appendUint32(buffer, row.owningPID)
	}
	return buffer
}

func udp6TableFixture(rows ...udp6Row) []byte {
	buffer := make([]byte, 4, 4+len(rows)*28)
	binary.LittleEndian.PutUint32(buffer[:4], uint32(len(rows)))
	for _, row := range rows {
		buffer = append(buffer, row.localAddr[:]...)
		buffer = appendUint32(buffer, row.localScopeID)
		buffer = appendUint32(buffer, row.localPort)
		buffer = appendUint32(buffer, row.owningPID)
	}
	return buffer
}

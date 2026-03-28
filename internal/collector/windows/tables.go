package windows

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"unsafe"

	"github.com/james/node-port-manager/internal/model"
	xwindows "golang.org/x/sys/windows"
)

const (
	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1
	tcpRowSize          = 24
	tcp6RowSize         = 56
	udpRowSize          = 12
	udp6RowSize         = 28

	tcpStateClosed      = 1
	tcpStateListen      = 2
	tcpStateSynSent     = 3
	tcpStateSynReceived = 4
	tcpStateEstablished = 5
	tcpStateFinWait1    = 6
	tcpStateFinWait2    = 7
	tcpStateCloseWait   = 8
	tcpStateClosing     = 9
	tcpStateLastAck     = 10
	tcpStateTimeWait    = 11
	tcpStateDeleteTCB   = 12
)

var (
	errTableBufferTooSmall = errors.New("windows table buffer too small")
	iphlpapi               = xwindows.NewLazySystemDLL("iphlpapi.dll")
	getExtendedTCPTable    = iphlpapi.NewProc("GetExtendedTcpTable")
	getExtendedUDPTable    = iphlpapi.NewProc("GetExtendedUdpTable")
)

type Collector interface {
	Collect() ([]model.PortRecord, error)
}

type Service struct {
	api tableAPI
}

type tableAPI interface {
	tcpTable() ([]byte, error)
	udpTable() ([]byte, error)
	tcp6Table() ([]byte, error)
	udp6Table() ([]byte, error)
}

type tableCaller func(buffer []byte, size *uint32, tableClass uint32) xwindows.Errno

type systemAPI struct{}

type tcpRow struct {
	state      uint32
	localAddr  uint32
	localPort  uint32
	remoteAddr uint32
	remotePort uint32
	owningPID  uint32
}

type udpRow struct {
	localAddr uint32
	localPort uint32
	owningPID uint32
}

type tcp6Row struct {
	localAddr     [16]byte
	localScopeID  uint32
	localPort     uint32
	remoteAddr    [16]byte
	remoteScopeID uint32
	remotePort    uint32
	state         uint32
	owningPID     uint32
}

type udp6Row struct {
	localAddr    [16]byte
	localScopeID uint32
	localPort    uint32
	owningPID    uint32
}

func NewService() *Service {
	return &Service{api: systemAPI{}}
}

func (s *Service) Collect() ([]model.PortRecord, error) {
	api := s.tableAPI()

	tcpBuffer, err := api.tcpTable()
	if err != nil {
		return nil, fmt.Errorf("read tcp table: %w", err)
	}
	tcpRecords, err := parseTCPTable(tcpBuffer)
	if err != nil {
		return nil, fmt.Errorf("parse tcp table: %w", err)
	}

	tcp6Buffer, err := api.tcp6Table()
	if err != nil {
		return nil, fmt.Errorf("read tcp6 table: %w", err)
	}
	tcp6Records, err := parseTCP6Table(tcp6Buffer)
	if err != nil {
		return nil, fmt.Errorf("parse tcp6 table: %w", err)
	}

	udpBuffer, err := api.udpTable()
	if err != nil {
		return nil, fmt.Errorf("read udp table: %w", err)
	}
	udpRecords, err := parseUDPTable(udpBuffer)
	if err != nil {
		return nil, fmt.Errorf("parse udp table: %w", err)
	}

	udp6Buffer, err := api.udp6Table()
	if err != nil {
		return nil, fmt.Errorf("read udp6 table: %w", err)
	}
	udp6Records, err := parseUDP6Table(udp6Buffer)
	if err != nil {
		return nil, fmt.Errorf("parse udp6 table: %w", err)
	}

	records := make([]model.PortRecord, 0, len(tcpRecords)+len(tcp6Records)+len(udpRecords)+len(udp6Records))
	records = append(records, tcpRecords...)
	records = append(records, tcp6Records...)
	records = append(records, udpRecords...)
	records = append(records, udp6Records...)
	return records, nil
}

func (s *Service) tableAPI() tableAPI {
	if s != nil && s.api != nil {
		return s.api
	}
	return systemAPI{}
}

func (systemAPI) tcpTable() ([]byte, error) {
	return fetchTable(getExtendedTCPTable, tcpTableOwnerPIDAll, xwindows.AF_INET)
}

func (systemAPI) udpTable() ([]byte, error) {
	return fetchTable(getExtendedUDPTable, udpTableOwnerPID, xwindows.AF_INET)
}

func (systemAPI) tcp6Table() ([]byte, error) {
	return fetchTable(getExtendedTCPTable, tcpTableOwnerPIDAll, xwindows.AF_INET6)
}

func (systemAPI) udp6Table() ([]byte, error) {
	return fetchTable(getExtendedUDPTable, udpTableOwnerPID, xwindows.AF_INET6)
}

func fetchTable(proc *xwindows.LazyProc, tableClass uint32, family uint32) ([]byte, error) {
	return fetchTableWithCaller(func(buffer []byte, size *uint32, tableClass uint32) xwindows.Errno {
		var bufferPtr uintptr
		if len(buffer) > 0 {
			bufferPtr = uintptr(unsafe.Pointer(&buffer[0]))
		}

		r1, _, _ := proc.Call(
			bufferPtr,
			uintptr(unsafe.Pointer(size)),
			0,
			uintptr(family),
			uintptr(tableClass),
			0,
		)

		return xwindows.Errno(r1)
	}, tableClass)
}

func fetchTableWithCaller(caller tableCaller, tableClass uint32) ([]byte, error) {
	var size uint32

	for {
		var buffer []byte
		if size > 0 {
			buffer = make([]byte, size)
		}

		status := caller(buffer, &size, tableClass)
		switch status {
		case 0:
			if len(buffer) == 0 {
				return []byte{0, 0, 0, 0}, nil
			}
			if size > uint32(len(buffer)) {
				return nil, errTableBufferTooSmall
			}
			return buffer[:int(size)], nil
		case xwindows.ERROR_INSUFFICIENT_BUFFER:
			if size <= uint32(len(buffer)) {
				if len(buffer) == 0 {
					size = 4
				} else {
					size = uint32(len(buffer) * 2)
				}
			}
			continue
		default:
			return nil, status
		}
	}
}

func parseTCPTable(buffer []byte) ([]model.PortRecord, error) {
	rows, err := parseTCPRows(buffer)
	if err != nil {
		return nil, err
	}

	records := make([]model.PortRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, normalizeTCPRow(row))
	}
	return records, nil
}

func parseTCP6Table(buffer []byte) ([]model.PortRecord, error) {
	rows, err := parseTCP6Rows(buffer)
	if err != nil {
		return nil, err
	}

	records := make([]model.PortRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, normalizeTCP6Row(row))
	}
	return records, nil
}

func parseUDPTable(buffer []byte) ([]model.PortRecord, error) {
	rows, err := parseUDPRows(buffer)
	if err != nil {
		return nil, err
	}

	records := make([]model.PortRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, normalizeUDPRow(row))
	}
	return records, nil
}

func parseUDP6Table(buffer []byte) ([]model.PortRecord, error) {
	rows, err := parseUDP6Rows(buffer)
	if err != nil {
		return nil, err
	}

	records := make([]model.PortRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, normalizeUDP6Row(row))
	}
	return records, nil
}

func parseTCPRows(buffer []byte) ([]tcpRow, error) {
	if len(buffer) < 4 {
		return nil, errTableBufferTooSmall
	}

	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	needed := 4 + count*tcpRowSize
	if len(buffer) < needed {
		return nil, errTableBufferTooSmall
	}

	rows := make([]tcpRow, 0, count)
	for offset := 4; offset < needed; offset += tcpRowSize {
		rows = append(rows, tcpRow{
			state:      binary.LittleEndian.Uint32(buffer[offset : offset+4]),
			localAddr:  binary.LittleEndian.Uint32(buffer[offset+4 : offset+8]),
			localPort:  binary.LittleEndian.Uint32(buffer[offset+8 : offset+12]),
			remoteAddr: binary.LittleEndian.Uint32(buffer[offset+12 : offset+16]),
			remotePort: binary.LittleEndian.Uint32(buffer[offset+16 : offset+20]),
			owningPID:  binary.LittleEndian.Uint32(buffer[offset+20 : offset+24]),
		})
	}

	return rows, nil
}

func parseUDPRows(buffer []byte) ([]udpRow, error) {
	if len(buffer) < 4 {
		return nil, errTableBufferTooSmall
	}

	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	needed := 4 + count*udpRowSize
	if len(buffer) < needed {
		return nil, errTableBufferTooSmall
	}

	rows := make([]udpRow, 0, count)
	for offset := 4; offset < needed; offset += udpRowSize {
		rows = append(rows, udpRow{
			localAddr: binary.LittleEndian.Uint32(buffer[offset : offset+4]),
			localPort: binary.LittleEndian.Uint32(buffer[offset+4 : offset+8]),
			owningPID: binary.LittleEndian.Uint32(buffer[offset+8 : offset+12]),
		})
	}

	return rows, nil
}

func parseTCP6Rows(buffer []byte) ([]tcp6Row, error) {
	if len(buffer) < 4 {
		return nil, errTableBufferTooSmall
	}

	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	needed := 4 + count*tcp6RowSize
	if len(buffer) < needed {
		return nil, errTableBufferTooSmall
	}

	rows := make([]tcp6Row, 0, count)
	for offset := 4; offset < needed; offset += tcp6RowSize {
		var row tcp6Row
		copy(row.localAddr[:], buffer[offset:offset+16])
		row.localScopeID = binary.LittleEndian.Uint32(buffer[offset+16 : offset+20])
		row.localPort = binary.LittleEndian.Uint32(buffer[offset+20 : offset+24])
		copy(row.remoteAddr[:], buffer[offset+24:offset+40])
		row.remoteScopeID = binary.LittleEndian.Uint32(buffer[offset+40 : offset+44])
		row.remotePort = binary.LittleEndian.Uint32(buffer[offset+44 : offset+48])
		row.state = binary.LittleEndian.Uint32(buffer[offset+48 : offset+52])
		row.owningPID = binary.LittleEndian.Uint32(buffer[offset+52 : offset+56])
		rows = append(rows, row)
	}

	return rows, nil
}

func parseUDP6Rows(buffer []byte) ([]udp6Row, error) {
	if len(buffer) < 4 {
		return nil, errTableBufferTooSmall
	}

	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	needed := 4 + count*udp6RowSize
	if len(buffer) < needed {
		return nil, errTableBufferTooSmall
	}

	rows := make([]udp6Row, 0, count)
	for offset := 4; offset < needed; offset += udp6RowSize {
		var row udp6Row
		copy(row.localAddr[:], buffer[offset:offset+16])
		row.localScopeID = binary.LittleEndian.Uint32(buffer[offset+16 : offset+20])
		row.localPort = binary.LittleEndian.Uint32(buffer[offset+20 : offset+24])
		row.owningPID = binary.LittleEndian.Uint32(buffer[offset+24 : offset+28])
		rows = append(rows, row)
	}

	return rows, nil
}

func normalizeTCPRow(row tcpRow) model.PortRecord {
	return model.PortRecord{
		Protocol:      "tcp",
		LocalAddress:  ipv4String(row.localAddr),
		LocalPort:     portValue(row.localPort),
		RemoteAddress: ipv4String(row.remoteAddr),
		RemotePort:    portValue(row.remotePort),
		State:         tcpStateString(row.state),
		PID:           int32(row.owningPID),
	}
}

func normalizeUDPRow(row udpRow) model.PortRecord {
	return model.PortRecord{
		Protocol:     "udp",
		LocalAddress: ipv4String(row.localAddr),
		LocalPort:    portValue(row.localPort),
		PID:          int32(row.owningPID),
	}
}

func normalizeTCP6Row(row tcp6Row) model.PortRecord {
	return model.PortRecord{
		Protocol:      "tcp",
		LocalAddress:  ipv6String(row.localAddr, row.localScopeID),
		LocalPort:     portValue(row.localPort),
		RemoteAddress: ipv6String(row.remoteAddr, row.remoteScopeID),
		RemotePort:    portValue(row.remotePort),
		State:         tcpStateString(row.state),
		PID:           int32(row.owningPID),
	}
}

func normalizeUDP6Row(row udp6Row) model.PortRecord {
	return model.PortRecord{
		Protocol:     "udp",
		LocalAddress: ipv6String(row.localAddr, row.localScopeID),
		LocalPort:    portValue(row.localPort),
		PID:          int32(row.owningPID),
	}
}

func ipv4String(value uint32) string {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], value)
	return net.IPv4(data[0], data[1], data[2], data[3]).String()
}

func ipv6String(value [16]byte, scopeID uint32) string {
	ip := net.IP(value[:])
	return ip.String()
}

func portValue(value uint32) uint32 {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], value)
	return uint32(binary.BigEndian.Uint16(data[:2]))
}

func tcpStateString(state uint32) string {
	switch state {
	case tcpStateClosed:
		return "CLOSED"
	case tcpStateListen:
		return "LISTEN"
	case tcpStateSynSent:
		return "SYN-SENT"
	case tcpStateSynReceived:
		return "SYN-RECEIVED"
	case tcpStateEstablished:
		return "ESTABLISHED"
	case tcpStateFinWait1:
		return "FIN-WAIT-1"
	case tcpStateFinWait2:
		return "FIN-WAIT-2"
	case tcpStateCloseWait:
		return "CLOSE-WAIT"
	case tcpStateClosing:
		return "CLOSING"
	case tcpStateLastAck:
		return "LAST-ACK"
	case tcpStateTimeWait:
		return "TIME-WAIT"
	case tcpStateDeleteTCB:
		return "DELETE-TCB"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", state)
	}
}

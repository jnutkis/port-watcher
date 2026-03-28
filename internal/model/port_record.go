package model

import "fmt"

type PortRecord struct {
	Protocol       string `json:"protocol"`
	LocalAddress   string `json:"localAddress"`
	LocalPort      uint32 `json:"localPort"`
	RemoteAddress  string `json:"remoteAddress,omitempty"`
	RemotePort     uint32 `json:"remotePort,omitempty"`
	State          string `json:"state,omitempty"`
	PID            int32  `json:"pid"`
	ProcessName    string `json:"processName"`
	ExecutablePath string `json:"executablePath,omitempty"`
	CommandLine    string `json:"commandLine,omitempty"`
	IsNode         bool   `json:"isNode"`
	NodeReason     string `json:"nodeReason,omitempty"`
	FirstSeenUnix  int64  `json:"firstSeenUnix"`
	LastSeenUnix   int64  `json:"lastSeenUnix"`
}

func (r PortRecord) IdentityKey() string {
	return fmt.Sprintf("%s|%s|%d|%d", r.Protocol, r.LocalAddress, r.LocalPort, r.PID)
}

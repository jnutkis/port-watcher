package detect

import "testing"

func TestDetectNode(t *testing.T) {
	tests := []struct {
		name        string
		processName string
		commandLine string
		wantNode    bool
	}{
		{name: "node exe", processName: "node.exe", wantNode: true},
		{name: "next dev via node", processName: "node.exe", commandLine: "node node_modules/next/dist/bin/next dev", wantNode: true},
		{name: "vite via pnpm", processName: "pnpm.exe", commandLine: "pnpm vite", wantNode: true},
		{name: "python", processName: "python.exe", commandLine: "python -m http.server", wantNode: false},
		{name: "unrelated word containing node", processName: "anode-helper.exe", commandLine: "anode-helper.exe --serve", wantNode: false},
		{name: "vitepress is not vite", processName: "cmd.exe", commandLine: "vitepress dev", wantNode: false},
		{name: "quoted windows node path", processName: "cmd.exe", commandLine: "\"C:\\Program Files\\nodejs\\node.exe\" app.js", wantNode: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := DetectNode(tt.processName, tt.commandLine)
			if got != tt.wantNode {
				t.Fatalf("DetectNode() = %v, want %v", got, tt.wantNode)
			}
		})
	}
}

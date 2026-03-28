package process

import "testing"

func TestLookup(t *testing.T) {
	svc := Service{
		Accessor: fakeAccessor{
			info: Info{
				PID:            4242,
				ProcessName:    "node.exe",
				ExecutablePath: `C:\Program Files\nodejs\node.exe`,
				CommandLine:    `node server.js`,
			},
		},
	}

	info, err := svc.Lookup(4242)
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	if info.ProcessName != "node.exe" {
		t.Fatalf("ProcessName = %q, want %q", info.ProcessName, "node.exe")
	}
	if info.ExecutablePath == "" || info.CommandLine == "" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestKill(t *testing.T) {
	svc := Service{Controller: fakeController{}}

	result := svc.Kill(4242)

	if !result.Killed {
		t.Fatalf("Killed = %v, want true", result.Killed)
	}
	if result.Status != "terminated" {
		t.Fatalf("Status = %q, want %q", result.Status, "terminated")
	}
	if result.Message != "process terminated" {
		t.Fatalf("Message = %q, want %q", result.Message, "process terminated")
	}
}

func TestKillNotFound(t *testing.T) {
	svc := Service{Controller: fakeController{err: ErrProcessNotFound}}

	result := svc.Kill(4242)

	if result.Killed {
		t.Fatalf("Killed = %v, want false", result.Killed)
	}
	if result.Status != "not-found" {
		t.Fatalf("Status = %q, want %q", result.Status, "not-found")
	}
	if result.Message == "" {
		t.Fatal("Message = empty, want not-found explanation")
	}
}

type fakeAccessor struct {
	info Info
	err  error
}

func (f fakeAccessor) Lookup(pid int32) (Info, error) {
	return f.info, f.err
}

type fakeController struct {
	err error
}

func (f fakeController) Kill(pid int32) error {
	return f.err
}

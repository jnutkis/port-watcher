package process

import (
	"errors"
	"os"
	"strings"
	"syscall"

	gopsutilprocess "github.com/shirou/gopsutil/v4/process"
)

var ErrProcessNotFound = errors.New("process not found")

type Info struct {
	PID            int32
	ProcessName    string
	ExecutablePath string
	CommandLine    string
}

type KillResult struct {
	PID     int32  `json:"pid"`
	Killed  bool   `json:"killed"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type Accessor interface {
	Lookup(pid int32) (Info, error)
}

type Controller interface {
	Kill(pid int32) error
}

type Service struct {
	Accessor   Accessor
	Controller Controller
}

type realAccessor struct{}

type realController struct{}

func NewService() Service {
	return Service{
		Accessor:   realAccessor{},
		Controller: realController{},
	}
}

func (s Service) Lookup(pid int32) (Info, error) {
	info, err := s.accessor().Lookup(pid)
	if err != nil {
		return Info{}, classifyProcessError(err)
	}
	return info, nil
}

func (s Service) Kill(pid int32) KillResult {
	err := classifyProcessError(s.controller().Kill(pid))
	if err == nil {
		return KillResult{
			PID:     pid,
			Killed:  true,
			Status:  "terminated",
			Message: "process terminated",
		}
	}

	if errors.Is(err, ErrProcessNotFound) {
		return KillResult{
			PID:     pid,
			Status:  "not-found",
			Message: "process not found or already exited",
		}
	}

	if isPermissionError(err) {
		return KillResult{
			PID:     pid,
			Status:  "denied",
			Message: "access denied while terminating process",
		}
	}

	return KillResult{
		PID:     pid,
		Status:  "error",
		Message: err.Error(),
	}
}

func (realAccessor) Lookup(pid int32) (Info, error) {
	proc, err := gopsutilprocess.NewProcess(pid)
	if err != nil {
		return Info{}, classifyProcessError(err)
	}

	info := Info{PID: pid}

	name, err := proc.Name()
	if err != nil {
		return Info{}, classifyProcessError(err)
	}
	info.ProcessName = name

	if exe, err := proc.Exe(); err == nil {
		info.ExecutablePath = exe
	} else if isNotFoundError(err) {
		return Info{}, ErrProcessNotFound
	}

	if cmdline, err := proc.Cmdline(); err == nil {
		info.CommandLine = cmdline
	} else if isNotFoundError(err) {
		return Info{}, ErrProcessNotFound
	}

	return info, nil
}

func (realController) Kill(pid int32) error {
	proc, err := gopsutilprocess.NewProcess(pid)
	if err != nil {
		return classifyProcessError(err)
	}
	return classifyProcessError(proc.Kill())
}

func (s Service) accessor() Accessor {
	if s.Accessor != nil {
		return s.Accessor
	}
	return realAccessor{}
}

func (s Service) controller() Controller {
	if s.Controller != nil {
		return s.Controller
	}
	return realController{}
}

func classifyProcessError(err error) error {
	if err == nil {
		return nil
	}
	if isNotFoundError(err) {
		return ErrProcessNotFound
	}
	return err
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrProcessNotFound) || errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrProcessDone) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "not found") ||
		strings.Contains(message, "already finished") ||
		strings.Contains(message, "already exited") ||
		strings.Contains(message, "does not exist") ||
		strings.Contains(message, "no such process") ||
		strings.Contains(message, "cannot find the file")
}

func isPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "access is denied")
}

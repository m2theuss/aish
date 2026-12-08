//go:build windows

package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modAdvapi32               = windows.NewLazySystemDLL("advapi32.dll")
	procCreateRestrictedToken = modAdvapi32.NewProc("CreateRestrictedToken")
)

const (
	winDisableMaxPrivilege          = 0x1
	jobObjectBasicUIRestrictions    = 4
	sddlMediumNoReadWriteUpInherit  = "S:(ML;OICI;NWNR;;;ME)"
	sddlLowIntegrityWritableInherit = "S:(ML;OICI;NW;;;LW)"
)

type jobObjectBasicUIRestrictionsInfo struct {
	UIRestrictionsClass uint32
}

func buildOSPlan(spec Spec) (Plan, error) {
	pol := buildWindowsPolicy(spec)
	var warnings []string

	// Layer 1: Job Object (KILL_ON_JOB_CLOSE + ActiveProcessLimit + basic UI restrictions).
	jobHandle, jobWarns, jobErr := createSandboxJobObject(pol)
	warnings = append(warnings, jobWarns...)
	if jobErr != nil {
		warnings = append(warnings, fmt.Sprintf("sandbox partial isolation: Job Object unavailable (%v)", jobErr))
	}

	// Layer 2: Protect sensitive directories (~/.ssh and aish ConfigDir) with Medium Integrity
	// No-Read-Up + No-Write-Up mandatory label so any Low Integrity process is denied read & write.
	labelWarns := protectSensitivePathsLowIntegrity(pol.DeniedPaths)
	warnings = append(warnings, labelWarns...)

	// Layer 3: Restricted Low-Integrity token when requested by policy (strict) and supported.
	var (
		tok         windows.Token
		sysProcAttr *syscall.SysProcAttr
	)
	if pol.UseLowIntegrity {
		// Grant Low Integrity write access on the temporary tab workspace (and any explicit WritableDirs).
		if err := grantLowIntegrityWrite(pol.LowWritableDirs); err != nil {
			warnings = append(warnings, fmt.Sprintf("sandbox partial isolation: could not prepare low-integrity workspace (%v); running with Job Object only", err))
		} else {
			createdTok, tokErr := createLowIntegrityToken()
			if tokErr != nil {
				warnings = append(warnings, fmt.Sprintf("sandbox partial isolation: restricted low-integrity token unavailable (%v); running with Job Object only", tokErr))
			} else {
				tok = createdTok
				sysProcAttr = &syscall.SysProcAttr{
					Token: syscall.Token(tok),
				}
			}
		}
	}

	var (
		closeOnce sync.Once
		mu        sync.Mutex
		closed    bool
	)

	closeFn := func() error {
		var firstErr error
		closeOnce.Do(func() {
			mu.Lock()
			closed = true
			j := jobHandle
			jobHandle = 0
			t := tok
			tok = 0
			mu.Unlock()

			if t != 0 {
				if err := t.Close(); err != nil && firstErr == nil {
					firstErr = err
				}
			}
			if j != 0 {
				if err := windows.CloseHandle(j); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		})
		return firstErr
	}

	var postStart func(pid int)
	if jobHandle != 0 {
		postStart = func(pid int) {
			if pid <= 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if closed || jobHandle == 0 {
				return
			}
			hProc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
			if err != nil {
				return
			}
			defer windows.CloseHandle(hProc)
			_ = windows.AssignProcessToJobObject(jobHandle, hProc)
		}
	}

	return Plan{
		Command:     spec.Command,
		Args:        append([]string(nil), spec.Args...),
		Env:         append([]string(nil), spec.Env...),
		Warnings:    warnings,
		SysProcAttr: sysProcAttr,
		PostStart:   postStart,
		Close:       closeFn,
	}, nil
}

func createSandboxJobObject(pol WindowsPolicy) (windows.Handle, []string, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, nil, err
	}

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = pol.JobLimitFlags
	info.BasicLimitInformation.ActiveProcessLimit = pol.ActiveProcessLimit

	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, nil, err
	}

	var warns []string
	if pol.UIRestrictions != 0 {
		uiInfo := jobObjectBasicUIRestrictionsInfo{UIRestrictionsClass: pol.UIRestrictions}
		if _, uiErr := windows.SetInformationJobObject(
			job,
			jobObjectBasicUIRestrictions,
			uintptr(unsafe.Pointer(&uiInfo)),
			uint32(unsafe.Sizeof(uiInfo)),
		); uiErr != nil {
			warns = append(warns, fmt.Sprintf("sandbox partial isolation: Job UI restrictions not applied (%v)", uiErr))
		}
	}

	return job, warns, nil
}

func createLowIntegrityToken() (windows.Token, error) {
	var curTok windows.Token
	access := uint32(windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ASSIGN_PRIMARY)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), access, &curTok); err != nil {
		return 0, fmt.Errorf("open process token: %w", err)
	}
	defer curTok.Close()

	var restricted windows.Token
	r1, _, e1 := procCreateRestrictedToken.Call(
		uintptr(curTok),
		uintptr(winDisableMaxPrivilege),
		0, 0,
		0, 0,
		0, 0,
		uintptr(unsafe.Pointer(&restricted)),
	)
	if r1 == 0 {
		return 0, fmt.Errorf("CreateRestrictedToken: %w", e1)
	}

	lowSID, err := windows.StringToSid("S-1-16-4096")
	if err != nil {
		_ = restricted.Close()
		return 0, fmt.Errorf("parse low integrity SID: %w", err)
	}
	tml := windows.Tokenmandatorylabel{
		Label: windows.SIDAndAttributes{
			Sid:        lowSID,
			Attributes: windows.SE_GROUP_INTEGRITY,
		},
	}
	if err := windows.SetTokenInformation(
		restricted,
		windows.TokenIntegrityLevel,
		(*byte)(unsafe.Pointer(&tml)),
		tml.Size(),
	); err != nil {
		_ = restricted.Close()
		return 0, fmt.Errorf("set low integrity level: %w", err)
	}
	return restricted, nil
}

func protectSensitivePathsLowIntegrity(paths []string) []string {
	var warns []string
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			warns = append(warns, fmt.Sprintf("sandbox partial isolation: cannot inspect %q (%v)", p, err))
			continue
		}
		if err := setPathMandatoryLabel(p, sddlMediumNoReadWriteUpInherit); err != nil {
			warns = append(warns, fmt.Sprintf("sandbox partial isolation: could not restrict %q (%v)", p, err))
			continue
		}
		if fi.IsDir() {
			entries, rerr := os.ReadDir(p)
			if rerr == nil {
				for _, e := range entries {
					_ = setPathMandatoryLabel(filepath.Join(p, e.Name()), sddlMediumNoReadWriteUpInherit)
				}
			}
		}
	}
	return warns
}

func grantLowIntegrityWrite(paths []string) error {
	for i, p := range paths {
		if p == "" {
			continue
		}
		fi, err := os.Stat(p)
		if err != nil {
			if !os.IsNotExist(err) {
				if i == 0 {
					return err
				}
				continue
			}
			// Create missing runtime directories (not files) so the label can be inherited.
			if filepath.Ext(p) == ".json" || os.MkdirAll(p, 0o700) != nil {
				continue
			}
			fi, err = os.Stat(p)
			if err != nil {
				continue
			}
		}
		if err := setPathMandatoryLabel(p, sddlLowIntegrityWritableInherit); err != nil && i == 0 {
			return err
		}
		if fi.IsDir() {
			// Label existing children too: inheritance only applies to newly created objects.
			_ = filepath.WalkDir(p, func(sub string, _ os.DirEntry, werr error) error {
				if werr != nil {
					return nil
				}
				if sub != p {
					_ = setPathMandatoryLabel(sub, sddlLowIntegrityWritableInherit)
				}
				return nil
			})
		}
	}
	return nil
}

func setPathMandatoryLabel(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	sacl, _, err := sd.SACL()
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.LABEL_SECURITY_INFORMATION,
		nil,
		nil,
		nil,
		sacl,
	)
	runtime.KeepAlive(sd)
	return err
}

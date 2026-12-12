package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

func projectsScheduler(action, script string) error {
	if action != "schedule" && action != "status" && action != "unschedule" {
		return fmt.Errorf("unknown scheduler action %q", action)
	}
	if !filepath.IsAbs(script) || strings.ContainsAny(script, "\x00\r\n") {
		return errors.New("projects scheduler requires an absolute, single-line script path")
	}
	if distro := os.Getenv("WSL_DISTRO_NAME"); runtime.GOOS == "linux" && distro != "" {
		current, err := user.Current()
		if err != nil {
			return err
		}
		return projectsWindowsTask(action, script, distro, current.Username, current.HomeDir)
	}
	return projectsUserScheduler(runtime.GOOS, action, script)
}

func projectsSchedulerCommand(name string, args ...string) error {
	cmd := projectsCommand(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func projectsUserScheduler(platform, action, script string) (result error) {
	const timer = "setupmjr-projects.timer"
	const label = "io.github.miguelrodo.setupmjr.projects"
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var dir string
	files := map[string]string{}
	switch platform {
	case "linux":
		config, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(config, "systemd", "user")
		// systemd expands specifiers and environment variables even inside quotes.
		path := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "%", "%%", "$", "$$").Replace(script)
		files["setupmjr-projects.service"] = fmt.Sprintf(`[Unit]
Description=Run the pj unattended queue

[Service]
Type=oneshot
ExecStart=/bin/bash --noprofile --norc "%s"
`, path)
		files[timer] = `[Unit]
Description=Run the pj unattended queue hourly

[Timer]
OnCalendar=hourly

[Install]
WantedBy=timers.target
`
	case "darwin":
		dir = filepath.Join(home, "Library", "LaunchAgents")
		files[label+".plist"] = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array>
<string>/bin/bash</string><string>--noprofile</string><string>--norc</string>
<string>%s</string></array>
<key>StartInterval</key><integer>3600</integer>
</dict></plist>
`, label, html.EscapeString(script))
	default:
		return errors.New("projects scheduling requires WSL, Linux user systemd or macOS launchd")
	}

	// Check the entire set before installing or removing any files.
	missing := []string{}
	for name, want := range files {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			missing = append(missing, name)
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("preserving non-regular %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != want {
			return fmt.Errorf("preserving unrelated or modified %s", path)
		}
	}
	if len(missing) == len(files) && action != "schedule" {
		fmt.Println("Projects scheduler is not installed")
		return nil
	}
	if action == "schedule" && len(missing) > 0 {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		// A failed registration must not leave a new login job behind.
		var created []string
		defer func() {
			if result != nil {
				for _, path := range created {
					result = errors.Join(result, os.Remove(path))
				}
			}
		}()
		for _, name := range missing {
			f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			created = append(created, f.Name())
			_, err = f.WriteString(files[name])
			if err := errors.Join(err, f.Close()); err != nil {
				return err
			}
		}
	}

	if platform == "linux" {
		switch action {
		case "status":
			return projectsSchedulerCommand("systemctl", "--user", "show", timer, "--property=LoadState,UnitFileState,ActiveState,NextElapseUSecRealtime")
		case "schedule":
			if err := projectsSchedulerCommand("systemctl", "--user", "daemon-reload"); err != nil {
				return err
			}
			return projectsSchedulerCommand("systemctl", "--user", "enable", "--now", timer)
		case "unschedule":
			if err := projectsSchedulerCommand("systemctl", "--user", "disable", "--now", timer); err != nil {
				return err
			}
		}
	} else {
		domain := fmt.Sprintf("gui/%d", os.Getuid())
		target := domain + "/" + label
		out, err := projectsCommand("launchctl", "print", target).CombinedOutput()
		if err != nil && !strings.Contains(string(out), "Could not find service") {
			return fmt.Errorf("launchctl print: %w: %s", err, out)
		}
		switch action {
		case "status":
			if err != nil {
				fmt.Println("Projects scheduler is not loaded")
			} else {
				// launchctl print also contains the process environment.
				for _, line := range strings.Split(string(out), "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "state = ") || strings.HasPrefix(line, "last exit code = ") {
						fmt.Println(line)
					}
				}
			}
			return nil
		case "schedule":
			if err == nil {
				return nil
			}
			return projectsSchedulerCommand("launchctl", "bootstrap", domain, filepath.Join(dir, label+".plist"))
		case "unschedule":
			if err == nil {
				if err := projectsSchedulerCommand("launchctl", "bootout", target); err != nil {
					return err
				}
			}
		}
	}
	for name := range files {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if platform == "linux" {
		return projectsSchedulerCommand("systemctl", "--user", "daemon-reload")
	}
	return nil
}

func projectsWindowsTask(action, script, distro, username, home string) error {
	if strings.ContainsAny(script+distro+username+home, "\x00\r\n\"%") {
		return errors.New("unsupported WSL task path, distribution or user")
	}
	// Keep user-controlled paths out of PowerShell syntax, including smart quotes.
	args := fmt.Sprintf(`-d "%s" -u "%s" --cd "%s" --exec /bin/bash --noprofile --norc "%s"`, distro, username, home, script)
	encoded := base64.StdEncoding.EncodeToString([]byte(args))
	ps := "$operation='" + action + "'\n" + `
$arguments = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + encoded + `'))
$ErrorActionPreference = 'Stop'
$name = 'pj unattended GitHub Projects'
$exe = Join-Path ([Environment]::SystemDirectory) 'wsl.exe'
$task = Get-ScheduledTask -TaskPath '\' | Where-Object TaskName -eq $name
if ($task) {
    $a = $task.Actions[0]
    $legacy = Join-Path $env:LOCALAPPDATA 'pj-scheduled\PjUnattendedLauncher-v1.exe'
    $source = [IO.Path]::ChangeExtension($legacy, 'cs')
    $old = $a.Execute -eq $legacy -and !$a.Arguments -and (Test-Path -LiteralPath $source) -and
        (Get-Content -Raw -LiteralPath $source).Contains('Arguments = "' + $arguments.Replace('"','') + '"')
    if ($task.Actions.Count -ne 1 -or (!$old -and ($a.Execute -ne $exe -or $a.Arguments -cne $arguments))) {
        throw 'Preserving a different Windows task with the same name'
    }
    if ($operation -eq 'unschedule') {
        $task | Unregister-ScheduledTask -Confirm:$false
        return
    }
    if ($old) { Write-Output 'Existing pj launcher retained' }
    $task | Select-Object TaskName,State
    $task | Get-ScheduledTaskInfo | Select-Object LastRunTime,LastTaskResult,NextRunTime | Format-List
    return
}
if ($operation -ne 'schedule') { Write-Output 'Projects scheduler is not installed'; return }
$now = Get-Date
$trigger = New-ScheduledTaskTrigger -Once -At $now.Date.AddHours($now.Hour + 1) -RepetitionInterval (New-TimeSpan -Hours 1)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Minutes 25)
$principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Limited
$job = New-ScheduledTaskAction -Execute $exe -Argument $arguments
Register-ScheduledTask -TaskName $name -TaskPath '\' -Action $job -Trigger $trigger -Principal $principal -Settings $settings
`
	return projectsSchedulerCommand("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)
}

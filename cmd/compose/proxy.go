package compose

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/container"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/proxy"
)

const launchdLabel = "dev.tunagi.proxy"

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist"), nil
}

func plistString(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return "<string>" + b.String() + "</string>"
}

func plist(exe, path, logFile string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>` + plistString(launchdLabel) + `
  <key>ProgramArguments</key><array>` + plistString(exe) + plistString("proxy") + `</array>
  <key>EnvironmentVariables</key><dict><key>PATH</key>` + plistString(path) + `</dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key>` + plistString(logFile) + `
  <key>StandardErrorPath</key>` + plistString(logFile) + `
</dict>
</plist>
`
}

func launchctl(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// The plist must name a path that survives `brew upgrade`, not the versioned Cellar path.
func installedExecutable() (string, error) {
	if path, err := exec.LookPath("tunagi"); err == nil {
		return filepath.Abs(path)
	}
	return os.Executable()
}

func uninstallProxy(cmd *cobra.Command) error {
	path, err := plistPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	_ = launchctl("bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+launchdLabel)
	fmt.Fprintf(cmd.OutOrStdout(), "Removed %s\n", path)
	return os.Remove(path)
}

func proxyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "proxy",
		Short: "Serve http://<service>.<project>.localhost:<port> for running services",
		RunE:  func(cmd *cobra.Command, _ []string) error { return serveProxy(cmd) },
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Run the proxy in the background at login (launchd user agent)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return installProxy(cmd) },
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "uninstall",
		Short: "Stop the background proxy and remove its launchd user agent",
		RunE:  func(cmd *cobra.Command, _ []string) error { return uninstallProxy(cmd) },
	})
	return cmd
}

func serveProxy(cmd *cobra.Command) error {
	s, err := loader.MachineSettings()
	if err != nil {
		return err
	}
	client := container.Client{Runner: container.Exec{}}
	fmt.Fprintf(cmd.ErrOrStderr(), "Listening on http://*.localhost:%d\n", s.ProxyPort)
	return proxy.Listen(cmd.Context(), s.ProxyPort, &proxy.Server{List: client.Containers})
}

func installProxy(cmd *cobra.Command) error {
	exe, err := installedExecutable()
	if err != nil {
		return err
	}
	containerBin, err := exec.LookPath("container")
	if err != nil {
		return fmt.Errorf("can't find the container command: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	if err := uninstallProxy(cmd); err != nil {
		return err
	}
	logFile := filepath.Join(home, "Library", "Logs", "tunagi-proxy.log")
	envPath := filepath.Dir(containerBin) + ":/usr/bin:/bin:/usr/sbin:/sbin"
	if err := writeFile(path, plist(exe, envPath, logFile)); err != nil {
		return err
	}
	if err := launchctl("bootstrap", "gui/"+strconv.Itoa(os.Getuid()), path); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Installed %s (log: %s)\n", path, logFile)
	return nil
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

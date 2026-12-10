package compose

import (
	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/paths"
	"github.com/sasaron/tunagi/internal/plugin"
)

func pluginCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "plugin", Short: "Manage the container CLI plugin that runs tunagi as `container " + plugin.Name + "`"}
	cmd.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Install tunagi as `container " + plugin.Name + "`",
		RunE:  func(cmd *cobra.Command, _ []string) error { return installPlugin(cmd) },
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "uninstall",
		Short: "Remove the `container " + plugin.Name + "` plugin",
		RunE:  func(cmd *cobra.Command, _ []string) error { return uninstallPlugin(cmd) },
	})
	return cmd
}

// pluginDirs returns container's plugin directory and the directory tunagi keeps the plugin in.
func pluginDirs(cmd *cobra.Command) (pluginsDir, own string, err error) {
	root, err := newClient().InstallRoot(cmd.Context())
	if err != nil {
		return "", "", err
	}
	pluginsDir, err = plugin.Dir(root)
	if err != nil {
		return "", "", err
	}
	data, err := paths.DataDir()
	if err != nil {
		return "", "", err
	}
	return pluginsDir, paths.ContainerPlugin(data, plugin.Name), nil
}

func installPlugin(cmd *cobra.Command) error {
	pluginsDir, own, err := pluginDirs(cmd)
	if err != nil {
		return err
	}
	exe, err := installedExecutable()
	if err != nil {
		return err
	}
	if err := plugin.Install(pluginsDir, own, exe); err != nil {
		return err
	}
	say(cmd.OutOrStdout(), "Installed `container %s` in %s\n", plugin.Name, pluginsDir)
	if plugin.Versioned(pluginsDir) {
		say(cmd.ErrOrStderr(), "warning: %s belongs to one Homebrew version of container, so `brew upgrade` removes the plugin. "+
			"The container system was started from a versioned path such as `brew services`. "+
			"Start it with `container system start` from the container on your PATH and run `tunagi plugin install` again.\n", pluginsDir)
	}
	return nil
}

func uninstallPlugin(cmd *cobra.Command) error {
	pluginsDir, own, err := pluginDirs(cmd)
	if err != nil {
		return err
	}
	removed, err := plugin.Uninstall(pluginsDir, own)
	if err != nil {
		return err
	}
	if removed {
		say(cmd.OutOrStdout(), "Removed `container %s` from %s\n", plugin.Name, pluginsDir)
	} else {
		say(cmd.OutOrStdout(), "`container %s` is not installed in %s\n", plugin.Name, pluginsDir)
	}
	return nil
}

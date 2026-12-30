package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hitzhangjie/gitbook/book"
	"github.com/hitzhangjie/gitbook/plugins"
	"github.com/spf13/cobra"
)

// NewPluginsCommand creates the plugins command group.
func NewPluginsCommand() *cobra.Command {
	var bookDir string

	cmd := &cobra.Command{
		Use:   "plugins",
		Short: "Manage built-in plugins in book.json",
		Long: "Enable, disable and configure built-in plugins such as plantuml and d2.\n" +
			"Run without a subcommand (or use 'gitbook plugins ui') to open the\n" +
			"interactive terminal UI.\n" +
			"Changes are written to plugins and pluginsConfig in book.json.",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsUI(bookDir)
		},
	}

	cmd.PersistentFlags().StringVarP(&bookDir, "book", "b", ".", "book directory (default: current directory)")

	uiCmd := &cobra.Command{
		Use:           "ui",
		Aliases:       []string{"tui"},
		Short:         "Open the interactive terminal configurator",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsUI(bookDir)
		},
	}

	listCmd := &cobra.Command{
		Use:           "list",
		Aliases:       []string{"ls"},
		Short:         "List built-in plugins and their status",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsList(bookDir)
		},
	}

	showCmd := &cobra.Command{
		Use:           "show <name>",
		Short:         "Show a plugin's current configuration",
		Args:          cobra.ExactArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsShow(bookDir, args[0])
		},
	}

	enableCmd := &cobra.Command{
		Use:           "enable <name>",
		Aliases:       []string{"on"},
		Short:         "Enable a plugin",
		Args:          cobra.ExactArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsEnable(bookDir, args[0])
		},
	}

	disableCmd := &cobra.Command{
		Use:           "disable <name>",
		Aliases:       []string{"off"},
		Short:         "Disable a plugin",
		Args:          cobra.ExactArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsDisable(bookDir, args[0])
		},
	}

	setCmd := &cobra.Command{
		Use:           "set <name> <key> <value>",
		Short:         "Set a plugin option",
		Long:          "Set a plugin option such as renderer, layout, theme, pad or timeout.\nUse 'gitbook plugins show <name>' to see available options.",
		Args:          cobra.ExactArgs(3),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsSet(bookDir, args[0], args[1], args[2])
		},
	}

	unsetCmd := &cobra.Command{
		Use:           "unset <name> <key>",
		Short:         "Remove a plugin option from book.json",
		Args:          cobra.ExactArgs(2),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPluginsUnset(bookDir, args[0], args[1])
		},
	}

	cmd.AddCommand(uiCmd, listCmd, showCmd, enableCmd, disableCmd, setCmd, unsetCmd)
	return cmd
}

func requirePlugin(name string) (plugins.Plugin, error) {
	p, ok := plugins.Find(name)
	if !ok {
		return plugins.Plugin{}, fmt.Errorf("unknown plugin %q (supported: %s)", name, strings.Join(plugins.Names(), ", "))
	}
	return p, nil
}

func runPluginsList(bookDir string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}

	fmt.Println("Supported plugins:")
	for _, p := range plugins.All() {
		enabled, err := pluginEnabled(doc, p)
		if err != nil {
			return err
		}
		status := "disabled"
		if enabled {
			status = "enabled"
		}
		fmt.Printf("  %-10s %-10s %s\n", p.Name, "["+status+"]", p.Description)
	}
	fmt.Println("\nRun 'gitbook plugins show <name>' to inspect a plugin's options.")
	return nil
}

func runPluginsShow(bookDir, name string) error {
	p, err := requirePlugin(name)
	if err != nil {
		return err
	}
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}

	enabled, err := pluginEnabled(doc, p)
	if err != nil {
		return err
	}
	listed, err := pluginListed(doc, p.Name)
	if err != nil {
		return err
	}
	configured, err := pluginConfigMap(doc, p.Name)
	if err != nil {
		return err
	}

	fmt.Printf("%s - %s\n", p.Name, p.Description)
	for _, opt := range p.Options {
		value := opt.Default
		explicit := false
		if v, ok := configured[opt.Name]; ok {
			value = v
			explicit = true
		} else if opt.Name == "enabled" {
			value = enabled
		}

		suffix := ""
		switch {
		case explicit:
		case opt.Name == "enabled" && enabled && listed:
			suffix = " (from plugins list)"
		default:
			suffix = " (default)"
		}
		fmt.Printf("  %-10s %s%s\n", opt.Name, formatPluginValue(value, opt), suffix)
	}
	return nil
}

func runPluginsEnable(bookDir, name string) error {
	p, err := requirePlugin(name)
	if err != nil {
		return err
	}
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	if err := enablePlugin(doc, p); err != nil {
		return err
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("Enabled plugin %s\n", p.Name)
	return nil
}

func runPluginsDisable(bookDir, name string) error {
	p, err := requirePlugin(name)
	if err != nil {
		return err
	}
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	if err := disablePlugin(doc, p); err != nil {
		return err
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("Disabled plugin %s\n", p.Name)
	return nil
}

func runPluginsSet(bookDir, name, key, raw string) error {
	p, err := requirePlugin(name)
	if err != nil {
		return err
	}
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	opt, value, err := setPluginOption(doc, p, key, raw)
	if err != nil {
		return err
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("Set %s.%s = %s\n", p.Name, opt.Name, formatConfigValue(value))
	return nil
}

func runPluginsUnset(bookDir, name, key string) error {
	p, err := requirePlugin(name)
	if err != nil {
		return err
	}
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	opt, removed, err := unsetPluginOption(doc, p, key)
	if err != nil {
		return err
	}
	if !removed {
		fmt.Printf("pluginsConfig.%s.%s is not set\n", p.Name, opt.Name)
		return nil
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("Removed pluginsConfig.%s.%s\n", p.Name, opt.Name)
	return nil
}

func pluginList(doc map[string]interface{}) ([]interface{}, error) {
	raw, ok := doc["plugins"]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("book.json: plugins must be an array")
	}
	return list, nil
}

func pluginListed(doc map[string]interface{}, name string) (bool, error) {
	list, err := pluginList(doc)
	if err != nil {
		return false, err
	}
	for _, item := range list {
		if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), name) {
			return true, nil
		}
	}
	return false, nil
}

func setPluginListed(doc map[string]interface{}, name string, listed bool) error {
	list, err := pluginList(doc)
	if err != nil {
		return err
	}

	result := make([]interface{}, 0, len(list)+1)
	found := false
	for _, item := range list {
		if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), name) {
			found = true
			if !listed {
				continue
			}
			result = append(result, name)
			continue
		}
		result = append(result, item)
	}
	if listed && !found {
		result = append(result, name)
	}
	doc["plugins"] = result
	return nil
}

func pluginsConfigMap(doc map[string]interface{}) (map[string]interface{}, error) {
	raw, ok := doc["pluginsConfig"]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("book.json: pluginsConfig must be an object")
	}
	return m, nil
}

func ensurePluginsConfigMap(doc map[string]interface{}) (map[string]interface{}, error) {
	m, err := pluginsConfigMap(doc)
	if err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]interface{}{}
		doc["pluginsConfig"] = m
	}
	return m, nil
}

func pluginConfigMap(doc map[string]interface{}, name string) (map[string]interface{}, error) {
	pc, err := pluginsConfigMap(doc)
	if err != nil || pc == nil {
		return nil, err
	}
	raw, ok := pc[name]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("book.json: pluginsConfig.%s must be an object", name)
	}
	return m, nil
}

func ensurePluginConfigMap(doc map[string]interface{}, name string) (map[string]interface{}, error) {
	pc, err := ensurePluginsConfigMap(doc)
	if err != nil {
		return nil, err
	}
	m, err := pluginConfigMap(doc, name)
	if err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]interface{}{}
		pc[name] = m
	}
	return m, nil
}

func pluginEnabled(doc map[string]interface{}, p plugins.Plugin) (bool, error) {
	configured, err := pluginConfigMap(doc, p.Name)
	if err != nil {
		return false, err
	}
	if configured != nil {
		if v, ok := configured["enabled"].(bool); ok {
			return v, nil
		}
	}
	return pluginListed(doc, p.Name)
}

func enablePlugin(doc map[string]interface{}, p plugins.Plugin) error {
	if err := setPluginListed(doc, p.Name, true); err != nil {
		return err
	}
	configured, err := ensurePluginConfigMap(doc, p.Name)
	if err != nil {
		return err
	}
	configured["enabled"] = true
	return nil
}

func disablePlugin(doc map[string]interface{}, p plugins.Plugin) error {
	if err := setPluginListed(doc, p.Name, false); err != nil {
		return err
	}
	configured, err := ensurePluginConfigMap(doc, p.Name)
	if err != nil {
		return err
	}
	configured["enabled"] = false
	return nil
}

func setPluginOption(doc map[string]interface{}, p plugins.Plugin, key, raw string) (plugins.Option, interface{}, error) {
	opt, ok := p.Option(key)
	if !ok {
		return plugins.Option{}, nil, fmt.Errorf("unknown option %q for plugin %s (available: %s)",
			key, p.Name, pluginOptionNames(p))
	}
	value, err := opt.Parse(raw)
	if err != nil {
		return plugins.Option{}, nil, err
	}

	if opt.Name == "enabled" {
		enabled, _ := value.(bool)
		if enabled {
			err = enablePlugin(doc, p)
		} else {
			err = disablePlugin(doc, p)
		}
		return opt, value, err
	}

	configured, err := ensurePluginConfigMap(doc, p.Name)
	if err != nil {
		return plugins.Option{}, nil, err
	}
	configured[opt.Name] = value
	return opt, value, nil
}

func unsetPluginOption(doc map[string]interface{}, p plugins.Plugin, key string) (plugins.Option, bool, error) {
	opt, ok := p.Option(key)
	if !ok {
		return plugins.Option{}, false, fmt.Errorf("unknown option %q for plugin %s (available: %s)",
			key, p.Name, pluginOptionNames(p))
	}
	pc, err := pluginsConfigMap(doc)
	if err != nil || pc == nil {
		return opt, false, err
	}
	raw, ok := pc[p.Name]
	if !ok || raw == nil {
		return opt, false, nil
	}
	configured, ok := raw.(map[string]interface{})
	if !ok {
		return opt, false, fmt.Errorf("book.json: pluginsConfig.%s must be an object", p.Name)
	}
	if _, exists := configured[opt.Name]; !exists {
		return opt, false, nil
	}
	delete(configured, opt.Name)
	if len(configured) == 0 {
		delete(pc, p.Name)
	}
	return opt, true, nil
}

func pluginOptionNames(p plugins.Plugin) string {
	names := make([]string, 0, len(p.Options))
	for _, opt := range p.Options {
		names = append(names, opt.Name)
	}
	return strings.Join(names, ", ")
}

func formatPluginValue(value interface{}, opt plugins.Option) string {
	if opt.Kind == plugins.KindString {
		if s, ok := value.(string); ok {
			if s == "" {
				return "(not set)"
			}
			return s
		}
	}
	if n, ok := value.(json.Number); ok {
		return n.String()
	}
	return fmt.Sprint(value)
}

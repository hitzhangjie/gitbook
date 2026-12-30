package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hitzhangjie/gitbook/book"
	"github.com/hitzhangjie/gitbook/plugins"
	"github.com/spf13/cobra"
)

// NewConfigCommand creates the config command group for editing book.json.
func NewConfigCommand() *cobra.Command {
	var bookDir string

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and edit book.json",
		Long: "Inspect and edit the complete book.json configuration, including\n" +
			"book metadata, structure, plugins, pluginsConfig and variables.",
	}

	cmd.PersistentFlags().StringVarP(&bookDir, "book", "b", ".", "book directory (default: current directory)")

	showCmd := &cobra.Command{
		Use:           "show",
		Aliases:       []string{"list", "ls"},
		Short:         "Show the current book.json",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigShow(bookDir)
		},
	}

	getCmd := &cobra.Command{
		Use:           "get <path>",
		Short:         "Get a value from book.json",
		Long:          "Get a value from book.json using a dot-separated path, e.g. title or pluginsConfig.d2.theme.",
		Args:          cobra.ExactArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigGet(bookDir, args[0])
		},
	}

	var forceString bool
	setCmd := &cobra.Command{
		Use:   "set <path> <value>",
		Short: "Set a value in book.json",
		Long: "Set a value in book.json using a dot-separated path.\n" +
			"Values are parsed as JSON when possible (true, 42, [...], {...}, \"text\");\n" +
			"otherwise they are stored as plain strings. Use --string to always store text.",
		Args:          cobra.ExactArgs(2),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigSet(bookDir, args[0], args[1], forceString)
		},
	}
	setCmd.Flags().BoolVar(&forceString, "string", false, "always store the value as a plain string")

	unsetCmd := &cobra.Command{
		Use:           "unset <path>",
		Short:         "Remove a value from book.json",
		Args:          cobra.ExactArgs(1),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigUnset(bookDir, args[0])
		},
	}

	editCmd := &cobra.Command{
		Use:           "edit",
		Short:         "Open book.json in your editor",
		Long:          "Open book.json in $VISUAL, $EDITOR or vi, then validate the JSON after the editor exits.",
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigEdit(bookDir)
		},
	}

	cmd.AddCommand(showCmd, getCmd, setCmd, unsetCmd, editCmd)
	return cmd
}

func resolveBookConfigPath(bookDir string) (string, error) {
	if err := book.ValidateBookRoot(bookDir); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(bookDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(absDir, "book.json"), nil
}

func runConfigShow(bookDir string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		return fmt.Errorf("failed to parse %s: %w", configPath, err)
	}
	fmt.Println(strings.TrimRight(out.String(), "\n"))
	return nil
}

func runConfigGet(bookDir, path string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	value, ok, err := book.GetPath(doc, path)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("config key %q is not set", path)
	}
	fmt.Println(formatConfigValue(value))
	return nil
}

func runConfigSet(bookDir, path, raw string, forceString bool) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}

	value, err := parseCLIConfigValue(raw, forceString)
	if err != nil {
		return err
	}
	if err := validateBookConfigValue(path, value); err != nil {
		return err
	}
	if err := book.SetPath(doc, path, value); err != nil {
		return err
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("%s = %s\n", path, formatConfigValue(value))
	return nil
}

func runConfigUnset(bookDir, path string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	doc, err := book.LoadRawConfig(configPath)
	if err != nil {
		return err
	}
	removed, err := book.UnsetPath(doc, path)
	if err != nil {
		return err
	}
	if !removed {
		fmt.Printf("%s is not set\n", path)
		return nil
	}
	if err := book.SaveRawConfig(configPath, doc); err != nil {
		return err
	}
	fmt.Printf("Removed %s\n", path)
	return nil
}

func runConfigEdit(bookDir string) error {
	configPath, err := resolveBookConfigPath(bookDir)
	if err != nil {
		return err
	}
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		editor = "vi"
	}

	cmd := exec.Command("sh", "-c", editor+` "$0"`, configPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor failed: %w", err)
	}

	if _, err := book.LoadRawConfig(configPath); err != nil {
		return fmt.Errorf("%s is not valid JSON after editing: %w", configPath, err)
	}
	fmt.Printf("Updated %s\n", configPath)
	return nil
}

func parseCLIConfigValue(raw string, forceString bool) (interface{}, error) {
	if forceString {
		return raw, nil
	}

	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var value interface{}
	if err := dec.Decode(&value); err != nil {
		if err == io.EOF {
			return raw, nil
		}
		return raw, nil
	}
	var extra interface{}
	if err := dec.Decode(&extra); err != io.EOF {
		return raw, nil
	}
	return value, nil
}

func formatConfigValue(value interface{}) string {
	if s, ok := value.(string); ok {
		return s
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}

func validateBookConfigValue(path string, value interface{}) error {
	parts := strings.Split(strings.TrimSpace(path), ".")
	for _, part := range parts {
		if part == "" {
			return fmt.Errorf("invalid config path %q", path)
		}
	}

	switch parts[0] {
	case "title", "author", "description", "language", "gitbook", "root":
		if len(parts) != 1 {
			return fmt.Errorf("%s is a string, it has no nested keys", parts[0])
		}
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%s must be a string (use --string to store raw text)", parts[0])
		}
	case "structure":
		if len(parts) == 1 {
			m, ok := value.(map[string]interface{})
			if !ok {
				return fmt.Errorf("structure must be an object")
			}
			for key, v := range m {
				if _, ok := v.(string); !ok {
					return fmt.Errorf("structure.%s must be a string", key)
				}
			}
		} else if len(parts) == 2 {
			if _, ok := value.(string); !ok {
				return fmt.Errorf("structure.%s must be a string", parts[1])
			}
		} else {
			return fmt.Errorf("invalid config path %q", path)
		}
	case "plugins":
		return validatePluginsValue(parts, value)
	case "pluginsConfig":
		return validatePluginsConfigValue(parts[1:], value)
	case "variables":
		if len(parts) == 1 {
			if _, ok := value.(map[string]interface{}); !ok {
				return fmt.Errorf("variables must be an object")
			}
		}
	}
	return nil
}

func validatePluginsValue(parts []string, value interface{}) error {
	if len(parts) == 1 {
		list, ok := value.([]interface{})
		if !ok {
			return fmt.Errorf("plugins must be an array of plugin names")
		}
		for i, item := range list {
			if _, ok := item.(string); !ok {
				return fmt.Errorf("plugins[%d] must be a string", i)
			}
		}
		return nil
	}
	if len(parts) != 2 {
		return fmt.Errorf("plugins is an array, expected plugins or plugins.<index>")
	}
	if _, ok := value.(string); !ok {
		return fmt.Errorf("plugins[%s] must be a string", parts[1])
	}
	return nil
}

func validatePluginsConfigValue(rest []string, value interface{}) error {
	if len(rest) == 0 {
		m, ok := value.(map[string]interface{})
		if !ok {
			return fmt.Errorf("pluginsConfig must be an object")
		}
		for pluginName, pluginValue := range m {
			if err := validatePluginConfigMap(pluginName, pluginValue); err != nil {
				return err
			}
		}
		return nil
	}

	pluginName := rest[0]
	if len(rest) == 1 {
		return validatePluginConfigMap(pluginName, value)
	}
	if len(rest) == 2 {
		return validatePluginOptionValue(pluginName, rest[1], value)
	}
	return fmt.Errorf("plugin options are scalar values, unexpected path under pluginsConfig.%s", pluginName)
}

func validatePluginConfigMap(pluginName string, value interface{}) error {
	m, ok := value.(map[string]interface{})
	if !ok {
		return fmt.Errorf("pluginsConfig.%s must be an object", pluginName)
	}
	for key, v := range m {
		if err := validatePluginOptionValue(pluginName, key, v); err != nil {
			return err
		}
	}
	return nil
}

func validatePluginOptionValue(pluginName, key string, value interface{}) error {
	p, ok := plugins.Find(pluginName)
	if !ok {
		return nil
	}
	opt, ok := p.Option(key)
	if !ok {
		return nil
	}
	if err := opt.Validate(value); err != nil {
		return fmt.Errorf("pluginsConfig.%s.%s: %w", p.Name, opt.Name, err)
	}
	return nil
}

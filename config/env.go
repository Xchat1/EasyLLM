package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// LoadEnv loads optional local configuration before Config is initialized.
// Process environment takes precedence, followed by the working directory's
// .env and then the per-user EasyLLM .env shared with the desktop app.
func LoadEnv() error {
	paths := []string{".env"}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		paths = append(paths, filepath.Join(dir, "EasyLLM", ".env"))
	}
	for _, path := range paths {
		if err := godotenv.Load(path); err != nil && !os.IsNotExist(err) {
			// Parser errors can contain the original line, including secrets.
			return fmt.Errorf("无法加载配置文件 %q，请检查文件权限及 .env 格式", path)
		}
	}
	return nil
}

package config

import (
	"bufio"
	"net"
	"os"
	"strings"
)

type Config struct {
	ServerAddr    string
	DBPath        string
	GeminiAPIKey  string
	GeminiModel   string
	DeepSeekKey   string
	DeepSeekModel string
}

// Load reads optional .env file from the working directory and resolves runtime config.
func Load(envPath string) (*Config, error) {
	if envPath != "" {
		if err := loadDotEnv(envPath); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}

	addr := strings.TrimSpace(os.Getenv("SERVER_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:8080"
	} else {
		// Ensure server only binds to loopback 127.0.0.1 per security policy.
		host, port, err := net.SplitHostPort(addr)
		if err != nil || port == "" {
			addr = "127.0.0.1:8080"
		} else if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = "./nalik.db"
	}

	return &Config{
		ServerAddr:    addr,
		DBPath:        dbPath,
		GeminiAPIKey:  strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:   strings.TrimSpace(os.Getenv("GEMINI_MODEL")),
		DeepSeekKey:   strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		DeepSeekModel: strings.TrimSpace(os.Getenv("DEEPSEEK_MODEL")),
	}, nil
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

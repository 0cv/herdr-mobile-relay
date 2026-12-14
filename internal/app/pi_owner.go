package app

import (
	"os"
	"path/filepath"
	"runtime"
)

func (s *Server) ownsPiIntegration() bool {
	backend := s.cfg.Backend
	if backend == "" {
		backend = "herdr"
	}
	return piIntegrationOwner(s.home, runtime.GOOS, backend, os.Getenv("HERDR_RELAY_INSTALLED_SERVICE") == "1")
}

func piIntegrationOwner(home, platform, backend string, service bool) bool {
	if !filepath.IsAbs(home) {
		return false
	}
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return false
	}
	for _, candidate := range []string{"herdr", "rex", "hc"} {
		name := "herdr-mobile-relay"
		if candidate != "herdr" {
			name += "-" + candidate
		}
		var path string
		switch platform {
		case "darwin":
			path = filepath.Join(home, "Library/LaunchAgents", "com."+name+".service.plist")
		case "linux":
			path = filepath.Join(home, ".config/systemd/user", name+".service")
		default:
			return false
		}
		file, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		return err == nil && file.Mode().IsRegular() && service && backend == candidate
	}
	return !service && backend == "herdr"
}

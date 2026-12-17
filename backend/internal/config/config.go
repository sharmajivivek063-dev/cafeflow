package config

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// LoadLocalEnv reads the repository's local configuration when launched from backend.
// Environment variables already set by the caller take precedence.
func LoadLocalEnv() error {
	if err := godotenv.Load("../.env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not load the local .env file")
	}
	return nil
}

type Config struct {
	Address, DSN     string
	Origins, Proxies []string
	Secure           bool
}

func Load() (Config, error) {
	if err := LoadLocalEnv(); err != nil {
		return Config{}, err
	}
	c := Config{Address: os.Getenv("HTTP_ADDR"), DSN: os.Getenv("DATABASE_DSN"), Secure: true}
	if c.Address == "" {
		c.Address = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(c.Address)
	if err != nil {
		return c, errors.New("HTTP_ADDR must use host:port format, such as 127.0.0.1:8080")
	}
	if c.DSN == "" {
		return c, errors.New("set DATABASE_DSN to connect to MySQL")
	}
	switch os.Getenv("COOKIE_INSECURE_LOCAL") {
	case "", "false":
	case "true":
		if !loopback(host) {
			return c, errors.New("COOKIE_INSECURE_LOCAL=true requires HTTP_ADDR to use localhost or a loopback IP")
		}
		c.Secure = false
	default:
		return c, errors.New("COOKIE_INSECURE_LOCAL must be true or false")
	}
	for _, o := range strings.Fields(os.Getenv("FRONTEND_ORIGINS")) {
		u, err := url.Parse(o)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery ||
			u.Fragment != "" || strings.Contains(o, "#") || (u.Scheme != "https" && !(u.Scheme == "http" && !c.Secure && loopback(u.Hostname()))) {
			return c, errors.New("FRONTEND_ORIGINS must contain exact HTTPS origins without paths. Local HTTP requires COOKIE_INSECURE_LOCAL=true")
		}
		c.Origins = append(c.Origins, o)
	}
	if len(c.Origins) == 0 {
		return c, errors.New("set FRONTEND_ORIGINS to the frontend URL, such as http://localhost:5173 for local development")
	}
	for _, p := range strings.Fields(os.Getenv("TRUSTED_PROXIES")) {
		prefix, err := netip.ParsePrefix(p)
		if err != nil || prefix.Bits() == 0 {
			return c, errors.New("TRUSTED_PROXIES must list specific IP ranges in CIDR notation")
		}
		c.Proxies = append(c.Proxies, p)
	}
	if !c.Secure && len(c.Proxies) > 0 {
		return c, errors.New("leave TRUSTED_PROXIES empty when COOKIE_INSECURE_LOCAL=true")
	}
	return c, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

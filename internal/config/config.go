package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Address       string
	TLSDomain     string
	DataBaseDSN   string
	SecretKey     string
	EnableHTTPS   bool
	AdminPassword string
	S3Endpoint    string
	S3Region      string
	S3Bucket      string
	S3AccessKey   string
	S3SecretKey   string
}

func Parse() *Config {
	cfg := &Config{}
	flag.StringVar(&cfg.Address, "a", "localhost:8080", "HTTP server listen address (host:port)")
	flag.StringVar(&cfg.TLSDomain, "domain", "", "public domain name for the TLS certificate")
	ps := fmt.Sprintf("postgres://%s:%s@localhost:5432/musicianBackSite?sslmode=disable", "musician", "musician")
	flag.StringVar(&cfg.DataBaseDSN, "d", ps, "dsn string for database setting")
	flag.StringVar(&cfg.S3Endpoint, "s3e", "", "S3 Endpoint")
	flag.StringVar(&cfg.S3Region, "s3r", "", "S3 Region")
	flag.StringVar(&cfg.S3Bucket, "s3b", "", "S3 Bucket")
	flag.StringVar(&cfg.S3AccessKey, "s3ak", "", "S3 Access Key")
	flag.StringVar(&cfg.S3SecretKey, "s3sk", "", "S3 Secret Key")
	flag.StringVar(&cfg.SecretKey, "k", "74c641ad72fa22c9", "Secret Key for JWT")
	flag.BoolVar(&cfg.EnableHTTPS, "s", false, "enable HTTPS")
	flag.StringVar(&cfg.AdminPassword, "p", "16d8bc1451a0ecf1726ffa89c0166e1b", "password for service admin methods")
	flag.Parse()

	if envRunAddr := os.Getenv("RUN_ADDRESS"); envRunAddr != "" {
		cfg.Address = envRunAddr
	}

	if envDomain := os.Getenv("TLS_DOMAIN"); envDomain != "" {
		cfg.TLSDomain = envDomain
	}

	if envRunAddr := os.Getenv("DATABASE_URI"); envRunAddr != "" {
		cfg.DataBaseDSN = envRunAddr
	}

	if v := os.Getenv("ENABLE_HTTPS"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.EnableHTTPS = b
		}
	}

	return cfg
}

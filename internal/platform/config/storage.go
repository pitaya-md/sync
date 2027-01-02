package config

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const StorageDisk = "disk"

func resolveStorageConfig() (S3Config, error) {
	backend, err := normalizeStorageBackend(os.Getenv("PITAYA_STORAGE_BACKEND"))
	if err != nil {
		return S3Config{}, err
	}

	if backend == StorageDisk {
		folder := storageValue("PITAYA_STORAGE_PATH")
		if !filepath.IsAbs(folder) {
			return S3Config{}, fmt.Errorf("PITAYA_STORAGE_PATH must be the full path of a folder when PITAYA_STORAGE_BACKEND is disk")
		}
		return S3Config{Backend: backend, Path: folder}, nil
	}

	endpoint := storageValue("PITAYA_STORAGE_ENDPOINT")
	accessKey := storageValue("PITAYA_STORAGE_ACCESS_KEY")
	secretKey := storageValue("PITAYA_STORAGE_SECRET_KEY")
	bucket := storageValue("PITAYA_STORAGE_BUCKET")
	region := storageValue("PITAYA_STORAGE_REGION")

	if backend == "local" {
		endpoint = cmp.Or(endpoint, "localhost:9000")
		accessKey = cmp.Or(accessKey, "minioadmin")
		secretKey = cmp.Or(secretKey, "minioadmin")
	}
	bucket = cmp.Or(bucket, "pitaya-snapshots")
	maxConcurrent, err := storageInt("PITAYA_STORAGE_MAX_CONCURRENT_REQUESTS", 64)
	if err != nil {
		return S3Config{}, err
	}
	if backend == "r2" {
		region = cmp.Or(region, "auto")
	}
	region = cmp.Or(region, "us-east-1")

	normalizedEndpoint, endpointUseSSL, err := normalizeStorageEndpoint(endpoint)
	if err != nil {
		return S3Config{}, err
	}
	useSSL := backend != "local"
	if endpointUseSSL != nil {
		useSSL = *endpointUseSSL
	}

	return S3Config{
		Backend:               backend,
		Endpoint:              normalizedEndpoint,
		AccessKey:             accessKey,
		SecretKey:             secretKey,
		Bucket:                bucket,
		UseSSL:                useSSL,
		Region:                region,
		CreateBucket:          backend == "local",
		MaxConcurrentRequests: maxConcurrent,
	}, nil
}

func normalizeStorageBackend(backend string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(backend))
	switch normalized {
	case "":
		return "local", nil
	case "local", "s3", "r2", StorageDisk:
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported storage backend %q", backend)
	}
}

func storageValue(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func normalizeStorageEndpoint(endpoint string) (string, *bool, error) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return "", nil, nil
	}

	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil {
			return "", nil, fmt.Errorf("invalid storage endpoint %q: %w", endpoint, err)
		}
		if parsed.Host == "" {
			return "", nil, fmt.Errorf("invalid storage endpoint %q: missing host", endpoint)
		}
		if parsed.Path != "" && parsed.Path != "/" {
			return "", nil, fmt.Errorf("invalid storage endpoint %q: endpoint must not include a path", endpoint)
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" {
			return "", nil, fmt.Errorf("invalid storage endpoint %q: endpoint must not include query or fragment", endpoint)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", nil, fmt.Errorf("invalid storage endpoint %q: unsupported scheme", endpoint)
		}
		useSSL := parsed.Scheme == "https"
		return parsed.Host, &useSSL, nil
	}

	if strings.Contains(trimmed, "/") {
		return "", nil, fmt.Errorf("invalid storage endpoint %q: endpoint must not include a path", endpoint)
	}

	return trimmed, nil, nil
}

func storageInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return value, nil
}

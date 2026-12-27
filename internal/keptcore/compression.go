package keptcore

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const GzipPrefix = "GZIP:"

// CompressPayload encodes value as "GZIP:<base64(gzip(json))>", matching GistBookmarkSync/src/logic/compression.ts.
func CompressPayload(v any) (string, error) {
	jsonBytes, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("encode json: %w", err)
	}
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(jsonBytes); err != nil {
		_ = gw.Close()
		return "", fmt.Errorf("gzip write: %w", err)
	}
	if err := gw.Close(); err != nil {
		return "", fmt.Errorf("gzip close: %w", err)
	}
	return GzipPrefix + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// DecompressBytes decodes raw gzip bytes (0x1F 0x8B), "GZIP:<base64>", bare base64 gzip, or plain JSON.
func DecompressBytes(raw []byte, out any) error {
	if len(raw) >= 2 && raw[0] == 0x1F && raw[1] == 0x8B {
		inflated, err := Gunzip(raw)
		if err != nil {
			return err
		}
		return json.Unmarshal(inflated, out)
	}
	return DecompressText(string(raw), out)
}

func DecompressText(text string, out any) error {
	trimmed := strings.TrimSpace(text)
	if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
		(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
		if err := json.Unmarshal([]byte(trimmed), out); err == nil {
			return nil
		}
	}

	b64 := trimmed
	if strings.HasPrefix(trimmed, GzipPrefix) {
		b64 = strings.TrimPrefix(trimmed, GzipPrefix)
	}
	if compressed, err := base64.StdEncoding.DecodeString(b64); err == nil {
		if inflated, err := Gunzip(compressed); err == nil {
			if err := json.Unmarshal(inflated, out); err == nil {
				return nil
			}
		}
	}

	if err := json.Unmarshal([]byte(trimmed), out); err != nil {
		return fmt.Errorf("无法解析数据（既非有效 JSON 也非 Gzip 格式）：%w", err)
	}
	return nil
}

func Gunzip(data []byte) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("gzip open: %w", err)
	}
	defer func() { _ = gr.Close() }()
	inflated, err := io.ReadAll(gr)
	if err != nil {
		return nil, fmt.Errorf("gzip read: %w", err)
	}
	return inflated, nil
}

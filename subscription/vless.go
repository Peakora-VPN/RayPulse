package subscription

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Peakora-VPN/RayPulse/logger"
	"github.com/Peakora-VPN/RayPulse/models"
)

func decodeVLESSOutbound(raw json.RawMessage) (map[string]any, error) {
	var outbound map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&outbound); err != nil {
		return nil, err
	}
	delete(outbound, "tag")
	delete(outbound, "metricsLabels")
	return outbound, nil
}

func rejectLocalVLESSOptions(proxy *models.ProxyConfig) bool {
	if option := localXrayOption(proxy.VLESSOutbound); option != "" {
		logger.Warn("Skipping remote VLESS outbound with local option %q", option)
		return true
	}
	return false
}

func filterShareLinks(data string) string {
	var safe []string
	for line := range strings.SplitSeq(data, "\n") {
		link, err := url.Parse(strings.TrimSpace(line))
		if err != nil || link.Scheme == "" {
			continue
		}
		// libXray builds the transport while parsing a share link.
		// Check embedded JSON before giving it to the core.
		query := link.Query()
		option := ""
		for _, name := range []string{"extra", "fm"} {
			raw := query.Get(name)
			if raw == "" {
				continue
			}
			var value any
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.UseNumber()
			if !json.Valid([]byte(raw)) || decoder.Decode(&value) != nil {
				option = name + " (invalid JSON)"
				break
			}
			if option = localXrayOption(value); option != "" {
				break
			}
		}
		if option != "" {
			logger.Warn("Skipping share link with unsupported option %q", option)
			continue
		}
		safe = append(safe, line)
	}
	return strings.Join(safe, "\n")
}

func localXrayOption(value any) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			switch strings.ToLower(key) {
			case "headers":
				continue
			case "certificatefile", "keyfile", "masterkeylog", "script", "dir":
				if text, ok := nested.(string); ok && text != "" {
					return key
				}
			case "service":
				if nested == "local" {
					return "local XDrive service"
				}
			}
			if option := localXrayOption(nested); option != "" {
				return option
			}
		}
	case []any:
		for _, nested := range typed {
			if option := localXrayOption(nested); option != "" {
				return option
			}
		}
	}
	return ""
}

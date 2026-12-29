package activitylog

import (
	"strings"

	"app/models"
)

// ParseUserAgent extracts browser, OS, and device flags from a User-Agent string
// without external dependencies.
func ParseUserAgent(ua string) models.BrowserDetail {
	detail := models.BrowserDetail{
		UserAgent:     ua,
		BrowserFamily: "Unknown",
		OSFamily:      "Unknown",
		DeviceFamily:  "Desktop",
	}
	if strings.TrimSpace(ua) == "" {
		detail.BrowserFamily = ""
		detail.OSFamily = ""
		detail.DeviceFamily = ""
		return detail
	}

	lower := strings.ToLower(ua)

	// Bot detection
	for _, botToken := range []string{"bot", "crawler", "spider", "slurp", "curl/", "wget/", "python-requests", "go-http-client", "postman", "insomnia", "headless"} {
		if strings.Contains(lower, botToken) {
			detail.IsBot = true
			detail.DeviceFamily = "Bot"
			break
		}
	}

	// Tablet / Mobile / Desktop detection
	switch {
	case strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") ||
		(strings.Contains(lower, "android") && !strings.Contains(lower, "mobile")):
		detail.IsTablet = true
		detail.DeviceFamily = "Tablet"
	case strings.Contains(lower, "mobile") || strings.Contains(lower, "iphone") ||
		strings.Contains(lower, "ipod") || strings.Contains(lower, "android"):
		detail.IsMobile = true
		detail.DeviceFamily = "Mobile"
	case !detail.IsBot:
		detail.IsDesktop = true
		detail.DeviceFamily = "Desktop"
	}

	// OS detection
	switch {
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad") || strings.Contains(lower, "ipod"):
		detail.OSFamily = "iOS"
		detail.OSVersion = extractVersionAfter(ua, "OS ", " ")
		detail.OSVersion = strings.ReplaceAll(detail.OSVersion, "_", ".")
	case strings.Contains(lower, "android"):
		detail.OSFamily = "Android"
		detail.OSVersion = extractVersionAfter(ua, "Android ", ";")
	case strings.Contains(lower, "mac os x"):
		detail.OSFamily = "macOS"
		detail.OSVersion = extractVersionAfter(ua, "Mac OS X ", ")")
		detail.OSVersion = strings.ReplaceAll(detail.OSVersion, "_", ".")
	case strings.Contains(lower, "windows nt"):
		detail.OSFamily = "Windows"
		detail.OSVersion = windowsVersion(extractVersionAfter(ua, "Windows NT ", ";"))
	case strings.Contains(lower, "cros"):
		detail.OSFamily = "ChromeOS"
	case strings.Contains(lower, "linux"):
		detail.OSFamily = "Linux"
	}

	// Browser detection (order matters: Edge/Opera before Chrome, Chrome before Safari)
	switch {
	case strings.Contains(lower, "edg/"):
		detail.BrowserFamily = "Edge"
		detail.BrowserVersion = extractTokenVersion(ua, "Edg/")
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera/"):
		detail.BrowserFamily = "Opera"
		if v := extractTokenVersion(ua, "OPR/"); v != "" {
			detail.BrowserVersion = v
		} else {
			detail.BrowserVersion = extractTokenVersion(ua, "Opera/")
		}
	case strings.Contains(lower, "firefox/"):
		detail.BrowserFamily = "Firefox"
		detail.BrowserVersion = extractTokenVersion(ua, "Firefox/")
	case strings.Contains(lower, "chrome/"):
		detail.BrowserFamily = "Chrome"
		detail.BrowserVersion = extractTokenVersion(ua, "Chrome/")
	case strings.Contains(lower, "crios/"):
		detail.BrowserFamily = "Chrome"
		detail.BrowserVersion = extractTokenVersion(ua, "CriOS/")
	case strings.Contains(lower, "safari/") && strings.Contains(lower, "version/"):
		detail.BrowserFamily = "Safari"
		detail.BrowserVersion = extractTokenVersion(ua, "Version/")
	case strings.Contains(lower, "curl/"):
		detail.BrowserFamily = "curl"
		detail.BrowserVersion = extractTokenVersion(ua, "curl/")
	}

	return detail
}

func extractTokenVersion(ua, prefix string) string {
	idx := strings.Index(ua, prefix)
	if idx < 0 {
		return ""
	}
	rest := ua[idx+len(prefix):]
	end := strings.IndexAny(rest, " ;)")
	if end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func extractVersionAfter(ua, prefix, stopChars string) string {
	idx := strings.Index(ua, prefix)
	if idx < 0 {
		return ""
	}
	rest := ua[idx+len(prefix):]
	end := strings.IndexAny(rest, stopChars+";)")
	if end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func windowsVersion(nt string) string {
	switch nt {
	case "10.0":
		return "10/11"
	case "6.3":
		return "8.1"
	case "6.2":
		return "8"
	case "6.1":
		return "7"
	default:
		return nt
	}
}

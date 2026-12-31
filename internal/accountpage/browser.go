package accountpage

import "strings"

type token struct{ sign, name string }

var browsers = []token{
	{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
	{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
}

var systems = []token{
	{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Mac OS X", "macOS"}, {"Windows", "Windows"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
}

func browserName(userAgent string) string {
	var names []string
	for _, known := range [][]token{browsers, systems} {
		for _, each := range known {
			if strings.Contains(userAgent, each.sign) {
				names = append(names, each.name)
				break
			}
		}
	}
	return strings.Join(names, ", ")
}

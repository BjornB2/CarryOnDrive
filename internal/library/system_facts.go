package library

import (
	"carryondrive/internal/uilocale"
	"fmt"
	"io/fs"
	"runtime"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// SystemFacts exposes only a fixed set of local readings. Return the formatted
// answer directly, without passing paths, identifiers or raw status to a model.
func (l *Library) SystemFacts(kind, lang string) (string, error) {
	if !uilocale.Valid(lang) {
		return "", fs.ErrInvalid
	}
	nl := lang == "nl"
	switch kind {
	case "clock":
		return clockFact(time.Now(), nl), nil
	case "storage":
		return storageFact(l.Status(), nl), nil
	case "system":
		total, _ := memory()
		return computerFact(runtime.GOOS, runtime.GOARCH, total, nl), nil
	default:
		return "", fs.ErrInvalid
	}
}

func clockFact(now time.Time, nl bool) string {
	stamp := now.Format("15:04 (UTC-07:00)")
	if !nl {
		return "According to the local clock, it is " + now.Format("Monday 2 January 2006") + " at " + stamp + "."
	}
	weekdays := [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}
	months := [...]string{"januari", "februari", "maart", "april", "mei", "juni", "juli", "augustus", "september", "oktober", "november", "december"}
	return fmt.Sprintf("Volgens de lokale klok is het %s %d %s %d om %s.", weekdays[now.Weekday()], now.Day(), months[now.Month()-1], now.Year(), stamp)
}

func storageFact(s Status, nl bool) string {
	if s.Detached || s.Total <= 0 || s.Free < 0 || s.Free > s.Total {
		if nl {
			return "De opslagruimte van de CarryOnDrive-schijf is nu niet beschikbaar."
		}
		return "Storage information for the CarryOnDrive disk is currently unavailable."
	}
	tag := language.English
	if nl {
		tag = language.Dutch
	}
	printer := message.NewPrinter(tag)
	gb := func(b int64) string {
		if b > 0 && b < 1e7 {
			return printer.Sprintf("< %.2f GB", 0.01)
		}
		return printer.Sprintf("%.2f GB", float64(b)/1e9)
	}
	free, total, used := gb(s.Free), gb(s.Total), gb(s.Total-s.Free)
	if nl {
		return fmt.Sprintf("Op de CarryOnDrive-schijf is %s vrij van %s. Er is %s in gebruik.", free, total, used)
	}
	return fmt.Sprintf("The CarryOnDrive disk has %s free out of %s. %s is in use.", free, total, used)
}

func computerFact(platform, arch string, total int64, nl bool) string {
	switch platform {
	case "darwin":
		platform = "macOS"
	case "windows":
		platform = "Windows"
	case "linux":
		platform = "Linux"
	}
	label := platform + " (" + arch + ")"
	if total <= 0 {
		if nl {
			return "Deze computer gebruikt " + label + ". De hoeveelheid RAM is onbekend."
		}
		return "This computer runs " + label + ". The amount of RAM is unknown."
	}
	ram := strings.TrimSuffix(fmt.Sprintf("%.1f", float64(total)/(1<<30)), ".0")
	if nl {
		return "Deze computer gebruikt " + label + " en heeft " + strings.ReplaceAll(ram, ".", ",") + " GiB RAM."
	}
	return "This computer runs " + label + " and has " + ram + " GiB of RAM."
}

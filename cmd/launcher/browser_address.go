package main

import (
	"fmt"
	"io"
)

// Native stdout is a machine protocol. Ordinary launchers print only the
// reusable loopback address, never the one-time fragment or API token.
func browserAddressNotice(w io.Writer, host, language string) {
	if language == "nl" {
		fmt.Fprintf(w, "\nOpen CarryOnDrive in je browser:\n  http://%s/\n\nJe kunt dit adres opnieuw openen in dezelfde browser zolang de launcher actief is.\nLaat dit launchervenster open.\n\n", host)
	} else {
		fmt.Fprintf(w, "\nOpen CarryOnDrive in your browser:\n  http://%s/\n\nYou can reopen this address in the same browser while the launcher is running.\nKeep this launcher window open.\n\n", host)
	}
}

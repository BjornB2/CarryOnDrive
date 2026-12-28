import {translatePair as uiPair} from "./i18n.ts";
import type { Book } from "./wiki";
export function SoftwareGuide({
  book: b,
  locale,
}: {
  book: Book;
  locale: string;
}) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  if (!b.SoftwareSeries || b.Purpose === "radio") return null;
  if (b.SoftwareSeries.startsWith("chromium-")) {
    return (
      <details class="software-guide">
        <summary>{t("Draagbaar gebruiken", "Portable use")}</summary>
        <p>
          {t(
            "Kies de versie voor je besturingssysteem en processor. Laat het ZIP-bestand op de schijf staan. Bij de volgende start controleert CarryOnDrive het bestand en opent het de app met een apart, tijdelijk browserprofiel.",
            "Choose the version for your operating system and processor. Leave the ZIP file on the drive. The next time you start CarryOnDrive, it checks the file and opens the app in a separate, temporary browser profile.",
          )}
        </p>
        <p>
          {t(
            "Als dat niet lukt, opent CarryOnDrive in je standaardbrowser. Je browserinstellingen blijven gelijk. Brave en Chrome blijven apart beschikbaar.",
            "If that fails, CarryOnDrive opens in your default browser. Your browser settings stay unchanged. Brave and Chrome remain available separately.",
          )}
        </p>
      </details>
    );
  }
  const bambu = b.Name.startsWith("bambu-");
  const browser = ["brave-macos-universal", "chrome-macos-universal"].includes(
    b.Name,
  );
  return (
    <details class="software-guide">
      <summary>
        {t("Offline gebruik en teststatus", "Offline use and test status")}
      </summary>
      <p>
        {browser
          ? t(
              "Op Apple Silicon getest met beide lokale flashers en webclients. In Brave is WadaMesh via de offline MeshCore-flasher op een T-Deck geflasht.",
              "Both local flashers and web clients tested on Apple Silicon. WadaMesh was flashed to a T-Deck using the offline MeshCore flasher in Brave.",
            )
          : t(
              "Installatie op een schone computer niet getest.",
              "Installation on a clean computer has not been tested.",
            )}
      </p>
      <p>
        {b.Platform === "Linux"
          ? t(
              "Bewaar vooraf ook de systeembibliotheken en dependencies van je distributie. AppImages kunnen FUSE vereisen.",
              "Prepare distribution dependencies and libraries in advance. AppImages may need FUSE.",
            )
          : t(
              "Controleer de processor en systeemversie. Installatie kan beheerdersrechten en aanvullende stuurprogramma’s vereisen.",
              "Check processor and OS compatibility. Installation may require administrator privileges and additional drivers.",
            )}
      </p>
      {["cad", "print"].includes(b.Purpose || "") && (
        <p>
          {t(
            "Bewaar een STL of 3MF met de juiste eenheden. Exporteer printer-, nozzle- en materiaalprofielen vooraf. Controleer of een USB-driver nodig is.",
            "Keep STL or 3MF files with the correct units. Export printer, nozzle and material profiles beforehand. Check whether a USB driver is required.",
          )}
        </p>
      )}
      {bambu && (
        <p>
          {t(
            "Voor Bambu Studio 02.09.02.65 hoort netwerkplug-in 02.09.02.50 bij hetzelfde platform. Voor lokaal slicen en exporteren is de plug-in optioneel. Gebruik bij voorkeur de ingebouwde installatie zolang je online bent. Bewaar het ZIP-bestand als reserve. Cloudfuncties werken niet offline. Handmatig herstel en printerverbinding zijn niet getest.",
            "Bambu Studio 02.09.02.65 pairs with network plug-in 02.09.02.50 on the same platform. The plug-in is optional for local slicing and export. Prefer the built-in setup while online. Keep the ZIP as a backup. Cloud features are unavailable offline. Manual recovery and printer connectivity are untested.",
          )}
        </p>
      )}
    </details>
  );
}

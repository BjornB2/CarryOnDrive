# Draagbare AI en indexering · 25 december 2026

Apple Silicon gebruikt Ollama met MLX. macOS Intel, Linux x64 en ARM64 en Windows x64 delen Qwen 3.5 4B Q4_K_M en de F16-beeldprojector via llama.cpp b13646. Windows heeft CPU- en Vulkan-pakketten. De Intel-build vereist macOS 13.3 of hoger en SSE4.2 en BMI2. Zie [Intel-build](INTEL-GGUF.md). Een modelvoorkeur in een formaat dat de andere computer niet ondersteunt blijft bewaard. De launcher zoekt op die computer een lokaal alternatief. Uit blijft uit.

Elke architectuur heeft een eigen map onder Apps/AI. De index gebruikt lokaal Ollama 0.40.22 met nomic-embed-text v1.5, 768 dimensies, Node, libzim en SQLite met sqlite-vec. De bestaande indexbestanden en modelopslag blijven op hun oude plaats. Houd de mapstructuur intact. De nieuwe Linux-libzim vereist glibc 2.34 op x64 of 2.39 op ARM64 en GLIBCXX 3.4.30. De extra rangschikker en de lokale SolidCraft-CLI zijn afzonderlijke platformgebonden onderdelen.

## Offline proef

Op Apple Silicon draaide een geïsoleerde kopie van de launcher met de bestanden van CarryOn. Via Rosetta maakte de Intel-launcher een index van een lokaal tekstdocument. Na afsluiten vond de Apple Silicon-launcher in dezelfde index de unieke tekst Kobalt-42. Beide runs gebruikten een sandbox met alleen lokale verbindingen. Apple Silicon beantwoordde de chatvraag en herkende rood, blauw en groen in de juiste volgorde. De Intel-worker verwerkte ook een echt ZIM-bestand, hervatte vanaf cursor 14 en vond het artikel over een pretzel knot.

De aparte Intel-modeltest met netwerkblokkade gaf Paris als hoofdstad van Frankrijk. De gecombineerde Intel-chatproef via de HTTP-route gaf 422 toen macOS een tweede sandbox weigerde. Beeldanalyse op Intel en de volledige uitvoering op Windows en Linux blijven te testen. Alle Go-producttests slaagden. De vier launchers en nieuwe pakketten zijn na installatie gecontroleerd met SHA-256.

## Praktijktest op de volgende computer

1. Start vanaf USB zonder internet. Kies op Omarchy de Linux x64-launcher. Controleer of de schijf het uitvoeren van programma’s toestaat.
2. Kies automatisch bij lokale AI en controleer de actieve modelnaam. Stel een korte vraag en laat een foto beschrijven.
3. Zoek in een eerder geïndexeerde bron. Indexeer daarna handmatig een kleine nieuwe bron. Pauzeer en hervat. Controleer de bronlink.
4. Sluit af, werp veilig uit en zoek op een tweede computer naar dezelfde inhoud.

De vorige vier launchers staan in Updates/Launcher-backups/20261225-142503-portable-AI. Sluit eerst de launcher af en controleer SHA256SUMS in die map voor herstel. Kopieer de vier bestanden uit de submap Launchers terug. ADDED.txt vermeldt de nieuw toegevoegde onderdelen. De oorspronkelijke index en voorkeuren hoeven niet teruggezet te worden.

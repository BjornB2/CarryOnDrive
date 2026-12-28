# Security and privacy

CarryOnDrive is intended to prepare and use a local collection. Local operation does not make the host computer, stored files or model output automatically trustworthy. The project is in publication preparation; no supported-release window or security certification is claimed yet.

## Reporting a concern

If the repository offers GitHub private vulnerability reporting, use it for a suspected security issue. If it does not, open a minimal issue asking the maintainer for a private reporting route. Do not publish exploit details, private documents, device keys or sensitive logs while arranging contact. No dedicated security email address is currently announced.

For ordinary non-sensitive bugs, use a normal issue with the version and reproduction steps. Please do not send a real personal library when a small synthetic example will reproduce the problem.

## What stays local — and what may connect

AI inference uses downloaded local models/runtimes rather than a cloud AI service. Online catalog checks and selected downloads contact their source providers; those providers can see the connection's IP address. Choose Always offline before saving setup if you do not want those source connections.

Saved conversations, supply plans and personal route files are not encrypted by CarryOnDrive. A saved answer can contain information from a temporary attachment even when the attachment itself was not retained. Temporary chat avoids saving that conversation. Browser/operating-system histories, backups and connected applications are outside this promise.

Operational logs are local and bounded to about 3 MiB. They record startup, platform and error categories rather than chat contents or HTTP request bodies. Conversation history is separate. Review any files before sharing them.

## Boundaries to preserve

- Download only from sources you trust. Checksums detect changes against an expected value; they are not malware scans or proof that the publisher's content is safe.
- New map ExtractIDs identify extraction plans. The completed output has a separately observed SHA-256. Do not confuse these with independently published publisher hashes.
- Keep the launcher/data folder under appropriate filesystem permissions. Close the app before replacing launchers, moving the library or ejecting a drive. Maintain separate backups of important data.
- Do not expose the local service through port forwarding, a reverse proxy or an unreviewed sharing tool. LAN/hotspot guest sharing is not a current supported feature.
- Treat imported documents and AI answers as untrusted information. Source text is not authority to execute commands. Inspect references and verify important instructions independently.
- MCP is Experimental. Connect only trusted local servers, inspect the destination and proposed action, and review the actual result. A local server can have capabilities or network behavior beyond CarryOnDrive. Consent is not a guarantee of correct execution.
- Downloading software or firmware does not authorize installation or flashing. Use compatible hardware and verify the external tool's requirements and provenance.

Do not disable operating-system security to work around an unknown download or execution failure. Report the failure with non-sensitive details instead.

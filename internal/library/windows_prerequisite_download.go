package library

import (
	"carryondrive/internal/reader"
	"context"
)

const aiWindowsPrerequisiteID = "ai-windows-vcredist-x64"
const windowsPrerequisitePath = "Apps/Prerequisites/VC_redist.x64.exe"

// A portable user download from Microsoft, never a redistributed launcher payload.
func windowsPrerequisitePackage() Package {
	available := true
	return Package{ID: aiWindowsPrerequisiteID, Series: aiWindowsPrerequisiteID, Kind: "software", Category: "software", Purpose: "ai", Platform: "all", Version: reader.PrerequisiteVersion, Publisher: "Microsoft", License: "Microsoft Visual C++ Runtime terms", NL: "Windows voorbereiden · Microsoft Visual C++", EN: "Prepare Windows · Microsoft Visual C++", DescriptionNL: "Download rechtstreeks van Microsoft om later ook zonder internet op Windows te kunnen installeren. Installatie blijft een aparte keuze op Windows.", DescriptionEN: "Download directly from Microsoft to prepare optional installation on Windows without internet. Installation remains a separate choice on Windows.", URL: reader.PrerequisiteURL, Size: reader.PrerequisiteSize, Digest: reader.PrerequisiteSHA256, DownloadAvailable: &available, SourceURL: "https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist/"}
}
func validWindowsPrerequisitePackage(p Package) bool {
	expected := windowsPrerequisitePackage()
	return p.ID == expected.ID && p.Kind == expected.Kind && p.Version == expected.Version && p.URL == expected.URL && p.Size == expected.Size && p.Digest == expected.Digest
}
func (l *Library) windowsPrerequisiteStatus(ctx context.Context) error {
	return l.checkedSetupFile(ctx, windowsPrerequisitePath, reader.PrerequisiteSize, reader.PrerequisiteSHA256)
}

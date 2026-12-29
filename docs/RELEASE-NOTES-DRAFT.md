# CarryOnDrive v1.0.5

Fixes map downloads failing with `permission denied` on exFAT storage after reaching completion. The final validation now compares the current open file identity with its current path; replaced files and hardlinks remain rejected. Verified completed checkpoints can be retried without deleting existing maps or other material.

All-platform downloads contain four launchers and README.txt. Individual downloads contain one launcher and README.txt. Full legal notices are included in the README appendix.

Validation: old bug reproduced on physical macOS/exFAT scratch storage; corrected fixtures, cancellation/resume, receipt/read and anti-replacement regressions pass. Full Go tests and vet pass. Windows/Linux builds are cross-compiled; no new physical hardware acceptance is claimed.
